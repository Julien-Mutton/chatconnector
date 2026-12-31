package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/tphakala/go-opus/oggopus"
	"golang.org/x/sys/cpu"
)

const (
	// Whisper "small" (MIT license), pinned: smaller models misunderstand Portuguese too often.
	modelURL  = "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-small-q5_1.bin"
	modelSum  = "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb"
	modelSize = 190085487

	speechRate   = 16000
	maxSpeech    = 30 * time.Minute
	maxHearTries = 3
	maxSound     = 10 << 20 // five minutes; Gemini takes 20 MB with everything around it
	noSpeech     = "(no speech found)"
)

//go:embed speech
var speechFiles embed.FS

// speech turns voice messages into text on this device.
type speech struct {
	dir   string
	exe   string
	set   *settings
	store *messageStore

	mu   sync.Mutex
	got  int64
	fail string
}

type speechState struct {
	On      bool   `json:"on"`
	Ready   bool   `json:"ready"`
	Percent int64  `json:"percent"`
	Error   string `json:"error"`
}

func (s *speech) model() string { return filepath.Join(s.dir, "model.bin") }

func (s *speech) state() speechState {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := os.Stat(s.model())
	return speechState{s.set.get().Voice, err == nil, s.got * 100 / modelSize, s.fail}
}

func (s *speech) report(got int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got, s.fail = got, ""
	if err != nil {
		s.fail = err.Error()
	}
}

func (s *speech) run(ctx context.Context) {
	for ; ctx.Err() == nil; pause(ctx, 3*time.Second) {
		if !s.set.get().Voice {
			if err := os.RemoveAll(s.dir); err != nil {
				slog.Error("speech model not removed", "err", err)
			}
			continue
		}
		program, err := s.prepare(ctx)
		if s.report(0, err); err != nil {
			slog.Warn("voice messages cannot be understood", "err", err)
			pause(ctx, time.Minute)
			continue
		}
		for ctx.Err() == nil && s.set.get().Voice {
			f, err := s.store.nextUnheard(ctx)
			if err != nil {
				break // usually nothing to do
			}
			text, err := s.hear(ctx, program, s.store.filePath(f.n))
			if err != nil {
				slog.Warn("voice message not understood", "err", err)
				err = s.store.fileFailed(ctx, f.n)
			} else {
				err = s.store.setSpoken(ctx, f, text)
			}
			if err != nil {
				slog.Error("voice message not saved", "err", err)
				break
			}
		}
	}
}

// prepare returns the program, after it downloaded the model once.
func (s *speech) prepare(ctx context.Context) (string, error) {
	if runtime.GOARCH == "amd64" && !cpu.X86.HasAVX2 || runtime.GOARCH == "arm64" && runtime.GOOS != "darwin" && !cpu.ARM64.HasASIMDDP {
		return "", errors.New("The processor of this device is too old for this.")
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", err
	}
	program := filepath.Join(filepath.Dir(s.exe), "libwhisper.so") // Android runs only files that came with the app
	if runtime.GOOS != "android" {
		body, err := speechFiles.ReadFile("speech/whisper")
		if err != nil {
			return "", errors.New("This build of ChatConnector comes without speech recognition.")
		}
		program = filepath.Join(s.dir, "whisper.exe")
		if old, err := os.ReadFile(program); err != nil || !bytes.Equal(old, body) {
			if err := os.WriteFile(program, body, 0o700); err != nil {
				return "", err
			}
		}
	}
	if _, err := os.Stat(s.model()); err == nil {
		return program, nil
	}
	return program, s.fetchModel(ctx)
}

func (s *speech) fetchModel(ctx context.Context) error {
	if free, err := freeDisk(s.dir); err != nil || free < minFreeDisk+modelSize {
		return errors.New("There is not enough free space for it.")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("The download did not work. It is tried again in a minute.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("The download did not work. It is tried again in a minute.")
	}
	part := s.model() + ".part"
	file, err := os.Create(part)
	if err != nil {
		return err
	}
	defer os.Remove(part)
	defer file.Close()
	sum := sha256.New()
	for got := int64(0); ; {
		n, err := io.CopyN(io.MultiWriter(file, sum), resp.Body, 1<<20)
		got += n
		if s.report(got, nil); err == io.EOF {
			break
		}
		if err != nil || got > modelSize {
			return errors.New("The download did not work. It is tried again in a minute.")
		}
		if !s.set.get().Voice {
			return errors.New("turned off")
		}
	}
	if hex.EncodeToString(sum.Sum(nil)) != modelSum {
		return errors.New("The download is damaged. It is tried again in a minute.")
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(part, s.model())
}

func (s *speech) hear(ctx context.Context, program, path string) (string, error) {
	const sound = "sound.wav"
	defer os.Remove(filepath.Join(s.dir, sound))
	if err := speechWAV(path, filepath.Join(s.dir, sound)); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	// Relative names: the program cannot open a Windows path with an accent in it.
	cmd := exec.CommandContext(ctx, program, "-m", filepath.Base(s.model()), "-f", sound, "-l", "auto", "-t", fmt.Sprint(min(4, runtime.NumCPU())), "-nt", "-np")
	cmd.Dir = s.dir
	hideWindow(cmd)
	var said, complaint bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &complaint
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, complaint.String()[max(0, complaint.Len()-300):])
	}
	if text := strings.Join(strings.Fields(strings.ToValidUTF8(said.String(), "")), " "); text != "" {
		return text, nil
	}
	return noSpeech, nil
}

// soundFor gives a voice message in a format that AI models take. None of them lists the one WhatsApp uses.
func soundFor(data []byte, dir string) (sound []byte, kind string, err error) {
	if kind = http.DetectContentType(data); kind == "application/ogg" {
		work, err := os.MkdirTemp(dir, "sound")
		if err != nil {
			return nil, "", err
		}
		defer os.RemoveAll(work)
		from, to := filepath.Join(work, "ogg"), filepath.Join(work, "wav")
		if err := os.WriteFile(from, data, 0o600); err != nil {
			return nil, "", err
		}
		if err := speechWAV(from, to); err != nil {
			return nil, "", err
		}
		if data, err = os.ReadFile(to); err != nil {
			return nil, "", err
		}
		kind = "audio/wav"
	} else if kind != "audio/mpeg" && kind != "audio/wave" {
		return nil, "", errors.New("this kind of sound file cannot be sent")
	}
	if len(data) > maxSound {
		return nil, "", errors.New("the voice message is too long to send as sound; the owner can switch on Turn voice messages into text in the settings of the ChatConnector app to get it as text")
	}
	return data, kind, nil
}

// speechWAV writes the sound of a voice message with one channel and 16 kHz, as the program needs it.
func speechWAV(from, to string) (err error) {
	defer recovered(&err)
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	voice, err := oggopus.NewDecoder(in)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Seek(44, io.SeekStart); err != nil {
		return err
	}
	out := bufio.NewWriter(file)
	group := make([]int16, oggopus.OutputSampleRate/speechRate*voice.Info().Channels) // becomes one sample
	size := uint32(0)
	for buffered := bufio.NewReader(voice); size < uint32(maxSpeech/time.Second)*speechRate*2; size += 2 {
		if err := binary.Read(buffered, binary.LittleEndian, group); err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		} else if err != nil {
			return err
		}
		sum := 0
		for _, sample := range group {
			sum += int(sample)
		}
		if err := binary.Write(out, binary.LittleEndian, int16(sum/len(group))); err != nil {
			return err
		}
	}
	if err := out.Flush(); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return binary.Write(file, binary.LittleEndian, struct {
		RIFF       [4]byte
		Rest       uint32
		WAVE       [8]byte
		Format     uint32
		PCM, Mono  uint16
		Rate, Flow uint32
		Block, Bit uint16
		Data       [4]byte
		Size       uint32
	}{[4]byte([]byte("RIFF")), 36 + size, [8]byte([]byte("WAVEfmt ")), 16, 1, 1, speechRate, speechRate * 2, 2, 16, [4]byte([]byte("data")), size})
}

func (s *messageStore) nextUnheard(ctx context.Context) (file, error) {
	return scanFile(s.db.QueryRowContext(ctx, fileColumns+`WHERE kind = 'audio' AND saved AND text = '' AND tries < ? ORDER BY tries, ts DESC LIMIT 1`, maxHearTries))
}

// setSpoken puts the words into the message too, so reading and searching find them.
func (s *messageStore) setSpoken(ctx context.Context, f file, text string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE messages SET text = '[audio] ' || ? WHERE chat = ? AND id = ? AND text = '[audio]'`, text, f.chat, f.id); err != nil {
		return err
	}
	return s.addFileText(ctx, f.n, text)
}
