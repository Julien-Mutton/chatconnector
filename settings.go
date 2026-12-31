package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	minPassword  = 12
	passwordCost = 600_000
)

// config is what settings.json holds. The password itself is never stored.
type config struct {
	Salt         string    `json:"salt"`
	PasswordHash string    `json:"password_hash"`
	NtfyURL      string    `json:"ntfy_url"`
	Callbacks    []string  `json:"allowed_callbacks"`
	Language     string    `json:"language"` // "pt" or "en", empty until the window was opened once
	Quiet        bool      `json:"no_notifications"`
	NgrokToken   string    `json:"ngrok_token"` // set: ngrok gives the address and not Tailscale
	AutoSend     bool      `json:"send_without_approval"`
	Owner        string    `json:"owner"` // the WhatsApp number that may receive codes
	PasskeyUser  []byte    `json:"passkey_user"`
	Passkeys     []passkey `json:"passkeys"`
	Voice        bool      `json:"understand_voice_messages"`
}

type settings struct {
	path string

	mu  sync.Mutex
	cfg config

	attempts sync.Mutex
}

func openSettings(dir string) (*settings, error) {
	s := &settings{path: filepath.Join(dir, "settings.json")}
	body, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(body, &s.cfg)
	portuguese.Store(s.cfg.Language == "pt")
	return s, err
}

func (s *settings) get() config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg
	c.Callbacks, c.Passkeys = slices.Clone(c.Callbacks), slices.Clone(c.Passkeys)
	return c
}

// update writes to a second file first, so a crash cannot leave half a settings file.
func (s *settings) update(change func(*config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cfg
	next.Callbacks, next.Passkeys = slices.Clone(next.Callbacks), slices.Clone(next.Passkeys)
	change(&next)
	body, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path+".new", body, 0o600); err != nil {
		return err
	}
	if err := os.Rename(s.path+".new", s.path); err != nil {
		return err
	}
	s.cfg = next
	portuguese.Store(next.Language == "pt")
	return nil
}

func hashPassword(password, salt string) (string, error) {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), passwordCost, sha256.Size)
	return hex.EncodeToString(key), err
}

// passwordOK checks one attempt at a time and holds the line for a second after
// a wrong one, so guessing from the internet runs at one try per second in total.
func (s *settings) passwordOK(given string) bool {
	s.attempts.Lock()
	defer s.attempts.Unlock()
	c := s.get()
	hash, err := hashPassword(given, c.Salt)
	if err == nil && c.PasswordHash != "" && subtle.ConstantTimeCompare([]byte(hash), []byte(c.PasswordHash)) == 1 {
		return true
	}
	time.Sleep(time.Second)
	return false
}

func (s *settings) setPassword(password string) error {
	if utf8.RuneCountInString(password) < minPassword {
		return fmt.Errorf("The password needs at least %d characters.", minPassword)
	}
	different := map[rune]bool{}
	for _, r := range password {
		different[r] = true
	}
	if len(different) < 6 || strings.Trim(password, "0123456789 -./") == "" {
		return errors.New("This password is too easy to guess. Mix words, or let ChatConnector create one.")
	}
	salt := rand.Text()
	hash, err := hashPassword(password, salt)
	if err != nil {
		return err
	}
	return s.update(func(c *config) { c.Salt, c.PasswordHash = salt, hash })
}

func (s *settings) setNtfy(raw string) error {
	if raw != "" {
		if u, err := url.Parse(raw); err != nil || u.Scheme != "https" || u.Host == "" {
			return errors.New("The alert address must start with https://")
		}
	}
	return s.update(func(c *config) { c.NtfyURL = raw })
}
