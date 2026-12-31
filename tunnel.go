package main

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/tsnet"
)

const renewBefore = 14 * 24 * time.Hour

type tunnelState struct {
	Provider  string `json:"provider"` // tailscale or ngrok
	State     string `json:"state"`    // off, starting, login, enable, online, error
	URL       string `json:"url"`
	LoginURL  string `json:"login_url"`
	EnableURL string `json:"enable_url"`
	Error     string `json:"error"`
	Expires   string `json:"expires"`
}

// tunnel gives the server a permanent public https address through Tailscale Funnel or, if the
// owner chose it, ngrok. Both run inside this program: nothing to install, no open ports.
type tunnel struct {
	mu     sync.Mutex
	state  tunnelState
	client *local.Client
}

func (t *tunnel) get() tunnelState {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

func (t *tunnel) set(change func(*tunnelState)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	change(&t.state)
}

func (t *tunnel) fail(err error) {
	if t.get().Error != err.Error() {
		slog.Error("public address", "err", err)
	}
	t.set(func(s *tunnelState) { s.State, s.Error = "error", err.Error() })
}

// renew asks Tailscale for a new sign-in link while the current one still works.
func (t *tunnel) renew(ctx context.Context) error {
	t.mu.Lock()
	client := t.client
	t.mu.Unlock()
	if client == nil {
		return nil
	}
	return client.StartLoginInteractive(ctx)
}

// run never returns before ctx ends. handler builds the public site once its address is known.
func (t *tunnel) run(ctx context.Context, dir string, h *health, handler func(publicURL string) http.Handler) {
	t.set(func(s *tunnelState) { s.State = "starting" })
	host := "chatconnector"
	if filepath.Base(dir) == oldName {
		host = "whatsmcp" // another name would change the address that AI apps and passkeys use
	}
	server := &tsnet.Server{
		Dir: filepath.Join(dir, "tailscale"), Hostname: host,
		Logf: func(string, ...any) {}, UserLogf: func(string, ...any) {},
	}
	defer server.Close()
	for ; ; pause(ctx, 10*time.Second) {
		if ctx.Err() != nil {
			return
		}
		client, err := server.LocalClient() // starts the server
		if err != nil {
			t.fail(err)
			continue
		}
		t.mu.Lock()
		t.client = client
		t.mu.Unlock()
		break
	}

	stopped := make(chan error, 1)
	serving := false
	for ; ctx.Err() == nil; pause(ctx, 2*time.Second) {
		select {
		case err := <-stopped:
			serving = false
			t.fail(err)
			continue
		default:
		}
		status, err := t.client.StatusWithoutPeers(ctx)
		if err != nil {
			t.fail(err)
			continue
		}
		t.set(func(s *tunnelState) { s.LoginURL = status.AuthURL })

		switch status.BackendState {
		case "NeedsLogin":
			if status.AuthURL == "" {
				if err := t.client.StartLoginInteractive(ctx); err != nil {
					t.fail(err)
					continue
				}
			}
			t.set(func(s *tunnelState) { s.State, s.Error = "login", "" })
			continue
		case "NeedsMachineAuth":
			t.set(func(s *tunnelState) {
				s.State, s.Error = "error", "Approve this device in the Tailscale admin console."
			})
			continue
		case "Running":
		default:
			t.set(func(s *tunnelState) { s.State, s.Error = "starting", "" })
			continue
		}

		h.clear("expiry")
		if expiry := status.Self.KeyExpiry; expiry != nil {
			t.set(func(s *tunnelState) { s.Expires = expiry.Format(time.RFC3339) })
			if time.Until(*expiry) < renewBefore {
				h.set("expiry", "The Tailscale sign-in ends on "+expiry.Format("2 January")+". Renew it in the app under Settings")
			}
		}
		if serving {
			t.set(func(s *tunnelState) { s.State, s.Error = "online", "" })
			continue
		}

		feature, err := t.client.QueryFeature(ctx, "funnel")
		if err != nil {
			t.fail(err)
			continue
		}
		if !feature.Complete {
			t.set(func(s *tunnelState) { s.State, s.EnableURL, s.Error = "enable", feature.URL, "" })
			if feature.URL == "" {
				t.set(func(s *tunnelState) { s.Error = feature.Text })
			}
			continue
		}
		listener, err := server.ListenFunnel("tcp", ":443", tsnet.FunnelOnly())
		if err != nil {
			t.fail(err)
			continue
		}
		publicURL := "https://" + server.CertDomains()[0]
		site := publicServer(handler(publicURL))
		go func() { stopped <- site.Serve(listener) }()
		serving = true
		slog.Info("public address ready", "url", publicURL)
		t.set(func(s *tunnelState) { s.State, s.URL, s.EnableURL, s.Error = "online", publicURL, "", "" })
	}
}

// publicServer keeps unused connections open for a while: through the tunnel a new one costs an AI app about a second.
func publicServer(site http.Handler) *http.Server {
	return &http.Server{Handler: site, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 10 * time.Minute}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
