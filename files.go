package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const (
	maxFileSize = 64 << 20
	// WhatsApp's servers forget files after some weeks. Newer ones are saved at once, older ones when they are opened.
	saveFilesFor = 14 * 24 * time.Hour
	maxFileTries = 5
)

// file is a photo, document or voice message. n names it in replies to AI apps and in the files folder.
type file struct {
	n                    int64
	chat, id, kind, name string
	fromMe, saved        bool
	ts                   int64
	text                 string // what was read from it earlier
	ref                  []byte
}

// fileRef is what WhatsApp needs to hand out the file.
type fileRef struct {
	Source  types.MessageSource
	Message []byte
}

func attachment(m *waE2E.Message) (kind, name string, only *waE2E.Message) {
	switch {
	case m.GetImageMessage() != nil:
		return "image", "", &waE2E.Message{ImageMessage: m.ImageMessage}
	case m.GetDocumentMessage() != nil:
		return "document", m.GetDocumentMessage().GetFileName(), &waE2E.Message{DocumentMessage: m.DocumentMessage}
	case m.GetAudioMessage() != nil:
		return "audio", "", &waE2E.Message{AudioMessage: m.AudioMessage}
	}
	return "", "", nil
}

func (s *messageStore) addFile(ctx context.Context, chat string, e *events.Message) error {
	kind, name, only := attachment(e.Message)
	if only == nil || e.IsViewOnce {
		return nil
	}
	message, err := proto.Marshal(only)
	if err != nil {
		return err
	}
	ref, err := json.Marshal(fileRef{e.Info.MessageSource, message})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO files (chat, id, kind, name, from_me, ts, ref) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		chat, e.Info.ID, kind, name, e.Info.IsFromMe, e.Info.Timestamp.Unix(), ref)
	return err
}

const fileColumns = `SELECT n, chat, id, kind, name, from_me, ts, saved, text, ref FROM files `

func scanFile(row interface{ Scan(...any) error }) (f file, err error) {
	err = row.Scan(&f.n, &f.chat, &f.id, &f.kind, &f.name, &f.fromMe, &f.ts, &f.saved, &f.text, &f.ref)
	return
}

func (s *messageStore) file(ctx context.Context, n int64) (file, error) {
	return scanFile(s.db.QueryRowContext(ctx, fileColumns+`WHERE n = ?`, n))
}

func (s *messageStore) nextUnsaved(ctx context.Context) (file, error) {
	return scanFile(s.db.QueryRowContext(ctx, fileColumns+`WHERE NOT saved AND tries < ? AND ts > ? ORDER BY tries, ts DESC LIMIT 1`,
		maxFileTries, time.Now().Add(-saveFilesFor).Unix()))
}

func (s *messageStore) filePath(n int64) string {
	return filepath.Join(s.dir, "files", strconv.FormatInt(n, 10))
}

func (s *messageStore) keepFile(ctx context.Context, n int64, data []byte) error {
	path := s.filePath(n)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE files SET saved = 1, tries = 0, size = ? WHERE n = ?`, len(data), n)
	if err != nil {
		return err
	}
	if known, err := res.RowsAffected(); err != nil || known == 1 {
		return err
	}
	return os.Remove(path) // the message was deleted during the download
}

func (s *messageStore) fileFailed(ctx context.Context, n int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET tries = tries + 1 WHERE n = ?`, n)
	return err
}

// addFileText remembers what an AI app read, see seenInOtherChat.
func (s *messageStore) addFileText(ctx context.Context, n int64, text string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET text = text || ?1 WHERE n = ?2 AND instr(text, ?1) = 0`, text, n)
	return err
}

// markSeen notes that an AI app got a picture or sound.
func (s *messageStore) markSeen(ctx context.Context, n int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET seen = ? WHERE n = ?`, time.Now().Unix(), n)
	return err
}

// mediaSeen reports whether an AI app got a picture or sound from another chat in the last hour. Its words cannot be compared with a draft.
func (s *messageStore) mediaSeen(ctx context.Context, chat string) (ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE chat <> ? AND NOT from_me AND seen > ?)`, chat, time.Now().Add(-time.Hour).Unix()).Scan(&ok)
	return
}

// deleteFile follows a deletion in WhatsApp. Like editMessage it only accepts the message's own sender.
func (s *messageStore) deleteFile(ctx context.Context, chat, id, sender string) error {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM files WHERE chat = ?1 AND id = ?2
		AND EXISTS (SELECT 1 FROM messages WHERE chat = ?1 AND id = ?2 AND sender = ?3) RETURNING n`, chat, id, sender)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return err
		}
		if err := os.Remove(s.filePath(n)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return rows.Err()
}

func (s *messageStore) fileUse(ctx context.Context) (count int, bytes int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(size), 0) FROM files WHERE saved`).Scan(&count, &bytes)
	return
}

// deleteAll forgets every message, file and draft. The link to WhatsApp and the logins stay.
func (s *messageStore) deleteAll(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM messages`, `INSERT INTO messages_fts (messages_fts) VALUES ('delete-all')`, `DELETE FROM files`, `DELETE FROM drafts`} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(s.dir, "files")); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `VACUUM; PRAGMA wal_checkpoint(TRUNCATE)`) // otherwise the text stays readable in the database file
	return err
}

/* ---------- WhatsApp ---------- */

// limited refuses downloads above maxFileSize: the size a sender states can be a lie.
type limited struct{ next http.RoundTripper }

type limitedBody struct {
	io.ReadCloser
	left int64
}

func (l limited) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := l.next.RoundTrip(r)
	if err == nil {
		resp.Body = &limitedBody{resp.Body, maxFileSize}
	}
	return resp, err
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if b.left -= int64(n); b.left < 0 {
		return 0, errTooLarge
	}
	return n, err
}

var errTooLarge = fmt.Errorf("the file is larger than %d MB", maxFileSize>>20)

// File returns the content of a file, from this device or else from WhatsApp.
func (w *whatsapp) File(ctx context.Context, f file) ([]byte, error) {
	if f.saved {
		return os.ReadFile(w.store.filePath(f.n))
	}
	var ref fileRef
	if err := json.Unmarshal(f.ref, &ref); err != nil {
		return nil, err
	}
	message := &waE2E.Message{}
	if err := proto.Unmarshal(ref.Message, message); err != nil {
		return nil, err
	}
	data, err := w.client.DownloadAny(ctx, message)
	if errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410) {
		if err = w.uploadAgain(ctx, f.id, ref.Source, message); err == nil {
			data, err = w.client.DownloadAny(ctx, message)
		}
	}
	if err != nil {
		return nil, err
	}
	return data, w.store.keepFile(ctx, f.n, data)
}

// uploadAgain asks the owner's phone for a file that WhatsApp's servers have forgotten and puts the new place into message.
func (w *whatsapp) uploadAgain(ctx context.Context, id string, source types.MessageSource, message *waE2E.Message) error {
	media := message.GetImageMessage().GetMediaKey()
	place := func(path *string) { message.ImageMessage.DirectPath = path }
	switch {
	case message.DocumentMessage != nil:
		media, place = message.DocumentMessage.GetMediaKey(), func(path *string) { message.DocumentMessage.DirectPath = path }
	case message.AudioMessage != nil:
		media, place = message.AudioMessage.GetMediaKey(), func(path *string) { message.AudioMessage.DirectPath = path }
	}
	answer := make(chan *events.MediaRetry, 1)
	w.uploads.Store(id, answer)
	defer w.uploads.Delete(id)
	if err := w.client.SendMediaRetryReceipt(ctx, &types.MessageInfo{ID: id, MessageSource: source}, media); err != nil {
		return err
	}
	select {
	case e := <-answer:
		result, err := whatsmeow.DecryptMediaRetryNotification(e, media)
		if err != nil {
			return err
		}
		if result.GetResult() != waMmsRetry.MediaRetryNotification_SUCCESS {
			return errors.New("WhatsApp no longer has this file, and neither does the owner's phone")
		}
		place(result.DirectPath)
		return nil
	case <-time.After(30 * time.Second):
		return errors.New("WhatsApp no longer has this file, and the owner's phone did not answer. Try again when the phone is online")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// saveFiles keeps new files on this device, one after the other.
func (w *whatsapp) saveFiles(ctx context.Context) {
	for ; ctx.Err() == nil; pause(ctx, 5*time.Second) {
		for w.Online() && ctx.Err() == nil {
			if free, err := freeDisk(w.store.dir); err != nil || free < 2*minFreeDisk {
				break // messages need the rest
			}
			f, err := w.store.nextUnsaved(ctx)
			if err != nil {
				break // usually nothing to do
			}
			limit, cancel := context.WithTimeout(ctx, 5*time.Minute)
			_, err = w.File(limit, f)
			cancel()
			if err != nil {
				slog.Warn("file not saved", "kind", f.kind, "err", err)
				if err := w.store.fileFailed(ctx, f.n); err != nil {
					slog.Error("file not marked", "err", err)
				}
				break
			}
		}
	}
}
