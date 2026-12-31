package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"
)

//go:embed ui
var uiFiles embed.FS

const (
	keyFile     = "window.key"
	keyHeader   = "X-Whatsmcp-Key"
	adminCookie = "whatsmcp"
	ticketTTL   = 5 * time.Minute
)

// loadKey creates the secret that only programs of this user can read. The app
// trades it for a one-time ticket, so the key never shows up in a browser's address.
// It survives restarts, so that an open window does too.
func loadKey(dir string) (string, error) {
	path := filepath.Join(dir, keyFile)
	if key, err := os.ReadFile(path); err == nil && len(key) > 0 {
		return string(key), nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	key := rand.Text()
	return key, os.WriteFile(path, []byte(key), 0o600)
}

func windowURL(dir string) (string, error) {
	key, err := os.ReadFile(filepath.Join(dir, keyFile))
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+adminAddr+"/ticket", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set(keyHeader, string(key))
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	ticket, err := io.ReadAll(io.LimitReader(resp.Body, 100))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the window server answered %s", resp.Status)
	}
	return "http://" + adminAddr + "/open?ticket=" + string(ticket), nil
}

type tickets struct {
	mu     sync.Mutex
	issued map[string]time.Time
}

func (t *tickets) issue() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.issued == nil {
		t.issued = map[string]time.Time{}
	}
	for ticket, at := range t.issued {
		if time.Since(at) > ticketTTL {
			delete(t.issued, ticket)
		}
	}
	ticket := rand.Text()
	t.issued[ticket] = time.Now()
	return ticket
}

func (t *tickets) use(ticket string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	at, ok := t.issued[ticket]
	delete(t.issued, ticket)
	return ok && time.Since(at) <= ticketTTL
}

func (s *service) isKey(given string) bool {
	return subtle.ConstantTimeCompare([]byte(given), []byte(s.key)) == 1
}

// adminRoutes serves the app window. It listens on this computer only and never on the public address.
func (s *service) adminRoutes() http.Handler {
	open := http.NewServeMux()
	open.HandleFunc("POST /ticket", func(w http.ResponseWriter, r *http.Request) {
		if !s.isKey(r.Header.Get(keyHeader)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		io.WriteString(w, s.tickets.issue())
	})
	open.HandleFunc("GET /open", func(w http.ResponseWriter, r *http.Request) {
		if s.tickets.use(r.FormValue("ticket")) {
			http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: s.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	// The public login page and notifications link here. Anyone on this computer can reach it, so it
	// hands out no access: it only makes the app open its own window on the owner's screen.
	for path, to := range map[string]string{"/forgot": "#password", "/show": ""} {
		page := map[string]any{"Path": path, "Android": runtime.GOOS == "android"}
		open.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) { render(w, http.StatusOK, "open-app", page) })
		open.HandleFunc("POST "+path, func(w http.ResponseWriter, _ *http.Request) {
			if err := s.openWindow(to); err != nil {
				serverError(w, err)
				return
			}
			render(w, http.StatusOK, "app-opened", page)
		})
	}

	private := http.NewServeMux()
	files, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err) // the folder is compiled in
	}
	private.Handle("GET /", http.FileServerFS(files))
	private.HandleFunc("GET /api/state", s.stateAPI)
	private.HandleFunc("GET /api/qr", s.qrAPI)
	private.HandleFunc("GET /api/log", s.logAPI)
	private.HandleFunc("GET /api/report", s.reportAPI)
	for path, action := range map[string]func(context.Context, map[string]string) (any, error){
		"password":      s.passwordAction,
		"pair":          s.pairAction,
		"unlink":        s.unlinkAction,
		"renew":         func(ctx context.Context, _ map[string]string) (any, error) { return nil, s.tunnel.renew(ctx) },
		"use-ngrok":     s.useNgrokAction,
		"use-tailscale": s.useTailscaleAction,
		"autostart": func(_ context.Context, in map[string]string) (any, error) {
			return nil, setAutostart(in["on"] == "true", s.exe)
		},
		"approval":  s.approvalAction,
		"confirm":   s.confirmAction,
		"reconnect": func(context.Context, map[string]string) (any, error) { return nil, s.whatsapp.Reconnect() },
		"notifications": func(_ context.Context, in map[string]string) (any, error) {
			return nil, s.set.update(func(c *config) { c.Quiet = in["on"] == "false" })
		},
		"voice": func(_ context.Context, in map[string]string) (any, error) {
			return nil, s.set.update(func(c *config) { c.Voice = in["on"] == "true" })
		},
		"delete-messages": s.confirmed(func(ctx context.Context, _ map[string]string) (any, error) { return nil, s.store.deleteAll(ctx) }),
		"language": func(_ context.Context, in map[string]string) (any, error) {
			return nil, s.set.update(func(c *config) { c.Language = in["language"] })
		},
		"test-notification": func(context.Context, map[string]string) (any, error) {
			return nil, s.showNotification(tr("This is a test. You get a message like this when WhatsApp disconnects or something else needs you."), "")
		},
		"confirm-link": func(context.Context, map[string]string) (any, error) {
			return s.tunnel.get().URL + "/confirm/" + s.gate.newLink(), nil
		},
		"send-code":      func(ctx context.Context, _ map[string]string) (any, error) { return nil, s.gate.sendCode(ctx) },
		"remove-passkey": s.confirmed(s.removePasskeyAction),
		"alerts":         func(_ context.Context, in map[string]string) (any, error) { return nil, s.set.setNtfy(in["url"]) },
		"disconnect-app": func(ctx context.Context, in map[string]string) (any, error) {
			return nil, s.store.disconnectApp(ctx, in["client"])
		},
		"allow-callback":    s.allowCallbackAction,
		"disallow-callback": s.disallowCallbackAction,
		"check-update":      func(ctx context.Context, _ map[string]string) (any, error) { return nil, s.updates.check(ctx) },
		"install-update":    s.installAction,
		"restart":           func(context.Context, map[string]string) (any, error) { s.stop(exitRestart); return nil, nil },
		"quit":              func(context.Context, map[string]string) (any, error) { s.stop(0); return nil, nil },
	} {
		private.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
			in := map[string]string{}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
				return
			}
			out, err := action(r.Context(), in)
			if err != nil {
				slog.Warn("action failed", "action", path, "err", err)
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": out})
		})
	}
	open.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(adminCookie)
		if err != nil || !s.isKey(cookie.Value) {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, "Open ChatConnector from the app itself: start it again and this window opens with access.")
			return
		}
		private.ServeHTTP(w, r)
	})
	protected := http.NewCrossOriginProtection().Handler(open)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A website can point its own name at this computer; only the real address may talk to the window server.
		if r.Host != adminAddr && r.Host != strings.Replace(adminAddr, "127.0.0.1", "localhost", 1) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		protected.ServeHTTP(w, r)
	})
}

type pendingDraft struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (s *service) stateAPI(w http.ResponseWriter, r *http.Request) {
	messages, chats, err := s.store.count(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	apps, err := s.store.connectedApps(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	drafts, err := s.pendingDrafts(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	files, bytes, err := s.store.fileUse(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	cfg := s.set.get()
	writeJSON(w, http.StatusOK, map[string]any{
		"version":   version,
		"password":  cfg.PasswordHash != "",
		"confirmed": s.gate.isConfirmed(),
		"can_code":  s.gate.canSendCode(),
		"passkeys":  passkeyList(cfg),
		"mobile":    runtime.GOOS == "android",
		"whatsapp":  map[string]any{"linked": s.whatsapp.Paired(), "online": s.whatsapp.Online(), "messages": messages, "chats": chats, "files": files, "file_bytes": bytes, "error": s.whatsapp.LastError()},
		"tunnel":    s.tunnel.get(),
		"apps":      apps,
		"drafts":    drafts,
		"problems":  s.health.list(),
		"blocked":   s.blocked.list(),
		"settings":  map[string]any{"autostart": autostartEnabled(), "autostart_note": autostartNote, "alerts": cfg.NtfyURL, "approval": !cfg.AutoSend, "notifications": !cfg.Quiet, "language": cfg.Language, "callbacks": cfg.Callbacks, "folder": s.dir},
		"voice":     s.speech.state(),
		"update":    s.updates.get(),
	})
}

func (s *service) pendingDrafts(ctx context.Context) ([]pendingDraft, error) {
	drafts, err := s.store.pendingDrafts(ctx)
	if err != nil || len(drafts) == 0 {
		return []pendingDraft{}, err
	}
	names, err := chatNames(ctx, s.whatsapp, s.store)
	if err != nil {
		return nil, err
	}
	out := []pendingDraft{}
	for _, d := range drafts {
		out = append(out, pendingDraft{names[d.Chat], s.tunnel.get().URL + "/approve/" + d.ID})
	}
	return out, nil
}

func (s *service) qrAPI(w http.ResponseWriter, r *http.Request) {
	text, err := s.whatsapp.QR()
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())})
}

func (s *service) logAPI(w http.ResponseWriter, r *http.Request) {
	text, err := s.log.tail(500)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": text})
}

// confirmed guards what would let somebody at an unlocked computer take over: they have to prove
// that they are the owner first.
func (s *service) confirmed(action func(context.Context, map[string]string) (any, error)) func(context.Context, map[string]string) (any, error) {
	return func(ctx context.Context, in map[string]string) (any, error) {
		if !s.gate.isConfirmed() {
			return nil, errConfirm
		}
		return action(ctx, in)
	}
}

// changeProvider restarts with another address service. Whoever controls that service's account
// controls the address, so once WhatsApp is linked only the owner may change it.
func (s *service) changeProvider(token string) error {
	if err := s.set.update(func(c *config) { c.NgrokToken = token }); err != nil {
		return err
	}
	s.stop(exitRestart)
	return nil
}

func (s *service) mayChangeProvider() bool { return !s.whatsapp.Paired() || s.gate.isConfirmed() }

func (s *service) useNgrokAction(ctx context.Context, in map[string]string) (any, error) {
	if !s.mayChangeProvider() {
		return nil, errConfirm
	}
	token, err := ngrokToken(in["token"])
	if err != nil {
		return nil, err
	}
	if err := checkNgrok(ctx, token); err != nil {
		return nil, err
	}
	return nil, s.changeProvider(token)
}

func (s *service) useTailscaleAction(context.Context, map[string]string) (any, error) {
	if !s.mayChangeProvider() {
		return nil, errConfirm
	}
	return nil, s.changeProvider("")
}

func (s *service) approvalAction(ctx context.Context, in map[string]string) (any, error) {
	off := in["on"] == "false"
	if off && !s.gate.isConfirmed() {
		return nil, errConfirm
	}
	return nil, s.set.update(func(c *config) { c.AutoSend = off })
}

func (s *service) confirmAction(_ context.Context, in map[string]string) (any, error) {
	if in["code"] != "" {
		return nil, s.gate.confirmCode(in["code"])
	}
	return nil, s.gate.confirmPassword(in["password"])
}

func (s *service) removePasskeyAction(_ context.Context, in map[string]string) (any, error) {
	return nil, s.set.update(func(c *config) {
		c.Passkeys = slices.DeleteFunc(c.Passkeys, func(k passkey) bool { return passkeyID(k) == in["id"] })
	})
}

func passkeyID(k passkey) string { return base64.RawURLEncoding.EncodeToString(k.Credential.ID) }

type passkeyInfo struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Added time.Time `json:"added"`
}

func passkeyList(c config) []passkeyInfo {
	list := []passkeyInfo{}
	for _, k := range c.Passkeys {
		list = append(list, passkeyInfo{passkeyID(k), k.Name, k.Added})
	}
	return list
}

// passwordAction needs a confirmation once there is a password.
func (s *service) passwordAction(ctx context.Context, in map[string]string) (any, error) {
	changed := s.set.get().PasswordHash != ""
	if changed && !s.gate.isConfirmed() {
		return nil, errConfirm
	}
	if err := s.set.setPassword(in["new"]); err != nil {
		return nil, err
	}
	s.gate.setConfirmed(time.Time{})
	if changed {
		go s.health.notify("The password was changed in the ChatConnector app")
	}
	return nil, s.store.disconnectAll(ctx)
}

func (s *service) pairAction(ctx context.Context, in map[string]string) (any, error) {
	return s.whatsapp.Pair(ctx, in["phone"])
}

func (s *service) unlinkAction(ctx context.Context, _ map[string]string) (any, error) {
	if err := s.whatsapp.Unlink(ctx); err != nil {
		return nil, err
	}
	s.stop(exitRestart)
	return nil, nil
}

func (s *service) installAction(ctx context.Context, _ map[string]string) (any, error) {
	if err := s.updates.install(context.WithoutCancel(ctx), s.exe); err != nil {
		return nil, err
	}
	slog.Info("update installed", "version", s.updates.get().Latest)
	s.stop(exitRestart)
	return nil, nil
}

func (s *service) allowCallbackAction(_ context.Context, in map[string]string) (any, error) {
	uri := in["uri"]
	if !slices.Contains(s.blocked.list(), uri) {
		return nil, errors.New("That request is no longer waiting.")
	}
	if err := s.set.update(func(c *config) { c.Callbacks = append(c.Callbacks, uri) }); err != nil {
		return nil, err
	}
	s.blocked.remove(uri)
	return nil, nil
}

func (s *service) disallowCallbackAction(_ context.Context, in map[string]string) (any, error) {
	s.blocked.remove(in["uri"])
	return nil, s.set.update(func(c *config) {
		c.Callbacks = slices.DeleteFunc(c.Callbacks, func(uri string) bool { return uri == in["uri"] })
	})
}

// blockedCallbacks remembers the last apps that were refused because their
// callback address is unknown, so the owner can allow one from the window.
type blockedCallbacks struct {
	mu   sync.Mutex
	uris []string
}

func (b *blockedCallbacks) add(uri string) {
	if len(uri) > 300 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.uris = slices.DeleteFunc(b.uris, func(u string) bool { return u == uri })
	b.uris = append(b.uris, uri)
	b.uris = b.uris[max(0, len(b.uris)-5):]
}

func (b *blockedCallbacks) remove(uri string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.uris = slices.DeleteFunc(b.uris, func(u string) bool { return u == uri })
}

func (b *blockedCallbacks) list() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string{}, b.uris...)
}
