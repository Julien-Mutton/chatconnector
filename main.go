// ChatConnector is a desktop app that lets AI apps read one person's WhatsApp and
// prepare messages that only that person can send.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

const (
	adminAddr   = "127.0.0.1:47321" // fixed, so that it also stops a second copy from starting
	childEnv    = "WHATSMCP_CHILD"  // the old name: after an update, the old version still starts the new one
	exitRestart = 10
	exitTaken   = 11
)

func main() {
	background := flag.Bool("background", false, "start without opening the window")
	link := flag.Bool("link", false, "print a one-time link to the window of the running app, for servers without a screen")
	flag.Parse()

	dir, err := dataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	switch {
	case os.Getenv(childEnv) != "":
		os.Exit(serve(dir))
	case *link:
		url, err := windowURL(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ChatConnector is not running:", err)
			os.Exit(1)
		}
		fmt.Println(url)
	default:
		startLog(dir)
		if err := supervise(dir, *background); err != nil {
			slog.Error("stopped", "err", err)
			os.Exit(1)
		}
	}
}

const oldName = "whatsMCP"

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func dataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	// Before version 1.5 the app was called whatsMCP. Its folder stays, because on Windows it cannot be renamed while in use.
	if old := filepath.Join(base, oldName); isDir(old) {
		return old, nil
	}
	dir := filepath.Join(base, "ChatConnector")
	return dir, os.MkdirAll(dir, 0o700)
}

// supervise runs the server as a second process and starts it again whenever it
// crashes, asks for a restart or has replaced itself with a new version.
func supervise(dir string, background bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if _, err := windowURL(dir); err == nil {
		if background {
			return nil
		}
		return showWindow(dir)
	}
	signal.Ignore(syscall.SIGHUP) // closing the terminal it was started from must not stop it
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !background {
		go func() {
			if err := showWindow(dir); err != nil {
				slog.Error("window not opened", "err", err)
			}
		}()
	}
	for {
		var stderr bytes.Buffer
		child := exec.CommandContext(ctx, exe)
		child.Env = append(os.Environ(), childEnv+"=1")
		if runtime.GOOS == "android" {
			child.Stdout = os.Stdout // carries the notifications
		}
		child.Stderr = &tailWriter{buf: &stderr, also: os.Stderr}
		if runtime.GOOS != "windows" {
			child.Cancel = func() error { return child.Process.Signal(syscall.SIGTERM) }
		}
		child.WaitDelay = 10 * time.Second
		started := time.Now()
		err := child.Run()
		if ctx.Err() != nil || err == nil {
			return nil
		}
		if child.ProcessState != nil {
			switch child.ProcessState.ExitCode() {
			case exitRestart:
				continue
			case exitTaken: // usually another copy that was still starting; its window opens instead
				return fmt.Errorf("the address %s is taken", adminAddr)
			}
		}
		slog.Error("the server stopped unexpectedly and will be started again", "err", err, "ran", time.Since(started).Round(time.Second), "output", stderr.String())
		if time.Since(started) < time.Minute { // it cannot start, so do not try all the time
			pause(ctx, 5*time.Second)
		}
	}
}

// tailWriter keeps the last output of the server, which is where a crash report ends up.
type tailWriter struct {
	buf  *bytes.Buffer
	also io.Writer
}

func (t *tailWriter) Write(p []byte) (int, error) {
	const keep = 4096
	t.buf.Write(p)
	if extra := t.buf.Len() - keep; extra > 0 {
		t.buf.Next(extra)
	}
	t.also.Write(p) // a windowed program has no stderr, and that is fine
	return len(p), nil
}

func showWindow(dir string) error {
	var url string
	var err error
	for range 60 {
		if url, err = windowURL(dir); err == nil {
			return openWindow(url)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

// serve is the server process. It returns the exit code that supervise acts on.
func serve(dir string) int {
	log := startLog(dir)
	listener, err := net.Listen("tcp", adminAddr)
	if err != nil {
		slog.Error("another program uses the port ChatConnector needs", "err", err)
		return exitTaken
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, err := newService(ctx, dir, log)
	if err != nil {
		slog.Error("start failed", "err", err)
		return 1
	}
	defer s.store.db.Close()
	defer s.whatsapp.client.Disconnect()
	slog.Info("started", "version", version)

	admin := &http.Server{Handler: s.adminRoutes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := admin.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("window server stopped", "err", err)
			s.stop(1)
		}
	}()
	go s.watch(ctx)
	go s.reconnectAfterSleep(ctx)
	go s.whatsapp.saveFiles(ctx)
	go s.speech.run(ctx)
	go s.runTunnel(ctx)

	code := 0
	select {
	case <-ctx.Done():
	case code = <-s.exit:
	}
	stop()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	admin.Shutdown(shutdown)
	return code
}
