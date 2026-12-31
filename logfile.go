package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	waLog "go.mau.fi/whatsmeow/util/log"
)

const maxLogSize = 2 << 20

// logFile keeps the current log and one older one, so logs never fill the disk.
type logFile struct {
	path string
	mu   sync.Mutex
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if info, err := os.Stat(l.path); err == nil && info.Size() > maxLogSize {
		if err := os.Rename(l.path, l.path+".old"); err != nil {
			return 0, err
		}
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return f.Write(p)
}

func (l *logFile) tail(lines int) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	body, err := os.ReadFile(l.path)
	if err != nil {
		return "", err
	}
	all := strings.Split(strings.TrimRight(string(body), "\n"), "\n")
	return strings.Join(all[max(0, len(all)-lines):], "\n"), nil
}

func startLog(dir string) *logFile {
	l := &logFile{path: filepath.Join(dir, "chatconnector.log")}
	slog.SetDefault(slog.New(slog.NewTextHandler(io.MultiWriter(l, os.Stderr), nil)))
	return l
}

// waLogger sends the WhatsApp library's messages to the same log.
type waLogger struct{ module string }

func (w waLogger) Errorf(msg string, args ...any) {
	slog.Error(fmt.Sprintf(msg, args...), "from", w.module)
}
func (w waLogger) Warnf(msg string, args ...any) {
	slog.Warn(fmt.Sprintf(msg, args...), "from", w.module)
}
func (w waLogger) Infof(msg string, args ...any) {
	slog.Info(fmt.Sprintf(msg, args...), "from", w.module)
}
func (w waLogger) Debugf(string, ...any)          {}
func (w waLogger) Sub(module string) waLog.Logger { return waLogger{w.module + "/" + module} }
