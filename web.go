package main

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"html/template"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
)

//go:embed pages.html
var pagesHTML string

var (
	pages    = template.Must(template.New("").Parse(pagesHTML))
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
}

// messenger is the part of WhatsApp the public site needs; tests replace it.
type messenger interface {
	Paired() bool
	Online() bool
	Send(ctx context.Context, chat, text string) error
	Contacts(ctx context.Context) (map[string]string, error)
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
	mux := http.NewServeMux()
	mux.Handle("/mcp", a.mcpHandler())
	a.oauthRoutes(mux)
	a.webRoutes(mux)
	return http.MaxBytesHandler(http.NewCrossOriginProtection().Handler(mux), 1<<20)
}

func render(w http.ResponseWriter, status int, page string, data any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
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
		render(w, http.StatusOK, "login", map[string]string{"Next": r.FormValue("next")})
	})
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("GET /{$}", a.loggedIn(func(w http.ResponseWriter, _ *http.Request) {
		render(w, http.StatusOK, "message", "whatsMCP is running. Messages waiting for approval open from the link your AI app shows, or from the app window.")
	}))
	mux.HandleFunc("GET /approve/{id}", a.loggedIn(a.approvePage))
	mux.HandleFunc("POST /approve/{id}", a.loggedIn(a.approve))
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	next := r.PostFormValue("next")
	if !nextPath.MatchString(next) {
		next = "/"
	}
	if !a.set.passwordOK(r.PostFormValue("password")) {
		render(w, http.StatusUnauthorized, "login", map[string]string{"Next": next, "Error": "Wrong password."})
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
