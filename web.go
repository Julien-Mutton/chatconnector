package main

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"regexp"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/klauspost/compress/gzhttp"
)

//go:embed pages.html
var pagesHTML string

//go:embed passkey.js
var passkeyJS string

var (
	pages    = template.Must(template.New("").Funcs(template.FuncMap{"t": tr, "portuguese": portuguese.Load}).Parse(pagesHTML))
	nextPath = regexp.MustCompile(`^/(approve/[A-Z0-9]+)?$`)
)

const sessionCookie = "__Host-session"

// app is the public site: the MCP endpoint, its login and the approval page.
type app struct {
	publicURL string
	set       *settings
	store     *messageStore
	health    *health
	wa        messenger
	blocked   *blockedCallbacks
	gate      *gate
	site      *webauthn.WebAuthn
}

// messenger is the part of WhatsApp the public site needs; tests replace it.
type messenger interface {
	Paired() bool
	Online() bool
	Send(ctx context.Context, chat, text string) error
	Contacts(ctx context.Context) (map[string]string, error)
	File(ctx context.Context, f file) ([]byte, error)
}

func chatNames(ctx context.Context, wa messenger, store *messageStore) (map[string]string, error) {
	names, err := wa.Contacts(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := store.groupNames(ctx)
	if err != nil {
		return nil, err
	}
	maps.Copy(names, groups)
	return names, nil
}

func (a *app) routes() http.Handler {
	u, err := url.Parse(a.publicURL)
	if err == nil {
		a.site, err = webauthn.New(&webauthn.Config{RPID: u.Hostname(), RPDisplayName: "ChatConnector", RPOrigins: []string{a.publicURL}})
	}
	if err != nil {
		slog.Error("passkeys are off", "err", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", gzhttp.GzipHandler(a.mcpHandler()))
	a.oauthRoutes(mux)
	a.webRoutes(mux)
	return http.MaxBytesHandler(http.NewCrossOriginProtection().Handler(mux), 1<<20)
}

func render(w http.ResponseWriter, status int, page string, data any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := pages.ExecuteTemplate(w, page, data); err != nil {
		slog.Error("render failed", "page", page, "err", err)
	}
}

func serverError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func (a *app) webRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		render(w, http.StatusOK, "login", map[string]any{"Next": r.FormValue("next"), "Passkeys": a.hasPasskeys()})
	})
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("GET /{$}", a.loggedIn(func(w http.ResponseWriter, _ *http.Request) {
		render(w, http.StatusOK, "message", "ChatConnector is running. Messages waiting for approval open from the link your AI app shows, or from the app window.")
	}))
	a.passkeyRoutes(mux)
	mux.HandleFunc("GET /approve/{id}", a.loggedIn(a.approvePage))
	mux.HandleFunc("POST /approve/{id}", a.loggedIn(a.approve))
}

func (a *app) hasPasskeys() bool {
	return a.site != nil && len(a.gate.owner(a.site.Config.RPID).keys) > 0
}

// isOwner checks the passkey or the password of a posted form.
func (a *app) isOwner(r *http.Request) error {
	if answer := r.PostFormValue("passkey"); answer != "" && a.site != nil {
		return a.gate.passkeyOK(a.site, answer)
	}
	if !a.set.passwordOK(r.PostFormValue("password")) {
		return errors.New("Wrong password.")
	}
	return nil
}

func (a *app) passkeyRoutes(mux *http.ServeMux) {
	if a.site == nil {
		return
	}
	answer := func(w http.ResponseWriter, out any, err error) {
		if err != nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": tr(err.Error())})
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
	mux.HandleFunc("GET /passkey.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		io.WriteString(w, passkeyJS)
	})
	mux.HandleFunc("POST /passkey/login", func(w http.ResponseWriter, _ *http.Request) {
		options, err := a.gate.beginLogin(a.site)
		answer(w, options, err)
	})
	mux.HandleFunc("GET /passkeys", func(w http.ResponseWriter, _ *http.Request) { render(w, http.StatusOK, "passkeys", nil) })
	mux.HandleFunc("POST /passkeys/begin", func(w http.ResponseWriter, r *http.Request) {
		if !a.set.passwordOK(r.PostFormValue("password")) {
			answer(w, nil, errors.New("Wrong password."))
			return
		}
		options, err := a.gate.beginPasskey(a.site)
		answer(w, options, err)
	})
	mux.HandleFunc("POST /passkeys/finish", func(w http.ResponseWriter, r *http.Request) {
		name := []rune(r.PostFormValue("name"))
		err := a.gate.finishPasskey(a.site, string(name[:min(len(name), 40)]), r.PostFormValue("passkey"))
		if err == nil {
			go a.health.notify("A passkey was added to ChatConnector")
		}
		answer(w, map[string]bool{"ok": true}, err)
	})
	mux.HandleFunc("GET /confirm/{link}", func(w http.ResponseWriter, r *http.Request) {
		if !a.gate.useLink(r.PathValue("link"), false) {
			render(w, http.StatusNotFound, "message", "This link expired. Start again in the ChatConnector app.")
			return
		}
		render(w, http.StatusOK, "confirm", map[string]string{"Link": r.PathValue("link")})
	})
	mux.HandleFunc("POST /confirm/{link}", func(w http.ResponseWriter, r *http.Request) {
		link := r.PathValue("link")
		if !a.gate.useLink(link, false) {
			render(w, http.StatusNotFound, "message", "This link expired. Start again in the ChatConnector app.")
			return
		}
		if err := a.gate.passkeyOK(a.site, r.PostFormValue("passkey")); err != nil {
			render(w, http.StatusUnauthorized, "confirm", map[string]string{"Link": link, "Error": err.Error()})
			return
		}
		a.gate.useLink(link, true)
		if err := a.gate.rememberOwner(true); err != nil {
			slog.Error("owner not saved", "err", err)
		}
		render(w, http.StatusOK, "message", "Confirmed. Go back to the ChatConnector app.")
	})
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	next := r.PostFormValue("next")
	if !nextPath.MatchString(next) {
		next = "/"
	}
	if err := a.isOwner(r); err != nil {
		render(w, http.StatusUnauthorized, "login", map[string]any{"Next": next, "Error": err.Error(), "Passkeys": a.hasPasskeys()})
		return
	}
	token, err := a.issue(r.Context(), grant{kind: "session"}, sessionTTL)
	if err != nil {
		serverError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (a *app) loggedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err == nil {
			_, err = a.lookup(r.Context(), "session", cookie.Value)
		}
		switch {
		case err == nil:
			next(w, r)
		case errors.Is(err, http.ErrNoCookie) || errors.Is(err, sql.ErrNoRows):
			http.Redirect(w, r, "/login?next="+r.URL.Path, http.StatusSeeOther)
		default:
			serverError(w, err)
		}
	}
}

func (a *app) approvePage(w http.ResponseWriter, r *http.Request) {
	d, err := a.store.draft(r.Context(), r.PathValue("id"))
	if errors.Is(err, sql.ErrNoRows) {
		render(w, http.StatusNotFound, "message", "This draft does not exist.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	risks, _, err := a.store.draftRisks(r.Context(), d)
	if err != nil {
		serverError(w, err)
		return
	}
	names, err := chatNames(r.Context(), a.wa, a.store)
	if err != nil {
		serverError(w, err)
		return
	}
	render(w, http.StatusOK, "approve", map[string]any{"Draft": d, "Name": names[d.Chat], "Risks": risks})
}

func (a *app) approve(w http.ResponseWriter, r *http.Request) {
	// Closing the tab must not abort a send halfway.
	ctx, id := context.WithoutCancel(r.Context()), r.PathValue("id")
	to := map[string]string{"approve": "sending", "reject": "rejected"}[r.PostFormValue("action")]
	if to == "" {
		render(w, http.StatusBadRequest, "message", "Unknown action.")
		return
	}
	if to == "sending" && !a.wa.Online() {
		render(w, http.StatusServiceUnavailable, "message", "WhatsApp is disconnected. Nothing was sent; the draft is still waiting.")
		return
	}
	d, err := a.store.draft(ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		serverError(w, err)
		return
	}
	moved, err := a.store.moveDraft(ctx, id, "pending", to)
	if err != nil {
		serverError(w, err)
		return
	}
	if !moved {
		render(w, http.StatusConflict, "message", "This draft is no longer waiting for approval. Nothing was sent now.")
		return
	}
	if to == "rejected" {
		render(w, http.StatusOK, "message", "Rejected. Nothing was sent.")
		return
	}
	if err := a.send(ctx, d); err != nil {
		render(w, http.StatusBadGateway, "message", "WhatsApp reported an error: "+err.Error()+". Check the chat on your phone before trying again.")
		return
	}
	render(w, http.StatusOK, "message", "Sent.")
}

// send delivers a draft that is already in state "sending" and records the outcome.
func (a *app) send(ctx context.Context, d draft) error {
	err, state := a.wa.Send(ctx, d.Chat, d.Text), "sent"
	if err != nil {
		slog.Error("send failed", "err", err)
		state = "failed"
	}
	if _, err := a.store.moveDraft(ctx, d.ID, "sending", state); err != nil {
		slog.Error("draft state not saved", "err", err)
	}
	return err
}
