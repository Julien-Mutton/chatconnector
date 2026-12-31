// whatsMCP lets AI apps read one person's WhatsApp and prepare messages that
// only that person can send.
package main

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const minPassword = 20

// messenger is the part of WhatsApp the HTTP side needs; tests replace it.
type messenger interface {
	Paired() bool
	Online() bool
	LastError() string
	QR() (string, error)
	Pair(ctx context.Context, phone string) (string, error)
	Send(ctx context.Context, chat, text string) error
	Contacts(ctx context.Context) (map[string]string, error)
}

type app struct {
	publicURL string
	password  string
	store     *messageStore
	health    *health
	wa        messenger
}

func (a *app) names(ctx context.Context) (map[string]string, error) {
	names, err := a.wa.Contacts(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := a.store.groupNames(ctx)
	if err != nil {
		return nil, err
	}
	maps.Copy(names, groups)
	return names, nil
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", a.mcpHandler())
	a.oauthRoutes(mux)
	a.webRoutes(mux)
	return http.MaxBytesHandler(http.NewCrossOriginProtection().Handler(mux), 1<<20)
}

func run() error {
	publicURL, password, dataDir := os.Getenv("PUBLIC_URL"), os.Getenv("PASSWORD"), os.Getenv("DATA_DIR")
	u, err := url.Parse(publicURL)
	local := err == nil && u.Scheme == "http" && u.Hostname() == "localhost"
	if err != nil || u.Scheme != "https" && !local || u.Host == "" || u.Path != "" {
		return errors.New("PUBLIC_URL must look like https://whatsmcp.your-tailnet.ts.net, with nothing after the host")
	}
	if len(password) < minPassword {
		return errors.New("PASSWORD must have at least 20 characters; generate one with: openssl rand -hex 24")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Docker starts the container again after any exit.
	restart := func() {
		slog.Warn("restarting")
		stop()
	}

	s, err := openStore(dataDir)
	if err != nil {
		return err
	}
	defer s.db.Close()
	h := newHealth(os.Getenv("NTFY_URL"))
	wa, err := newWhatsapp(ctx, dataDir, s, h, restart)
	if err != nil {
		return err
	}
	defer wa.client.Disconnect()
	a := &app{publicURL: publicURL, password: password, store: s, health: h, wa: wa}

	server := &http.Server{Addr: os.Getenv("LISTEN"), Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	go a.watch(dataDir, os.Getenv("PING_URL"), restart)
	slog.Info("ready", "url", publicURL)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}

func main() {
	if err := run(); err != nil {
		slog.Error("stopped", "err", err)
		os.Exit(1)
	}
}
