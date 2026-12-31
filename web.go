package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"regexp"

	"rsc.io/qr"
)

//go:embed pages.html
var pagesHTML string

var (
	pages    = template.Must(template.New("").Parse(pagesHTML))
	nextPath = regexp.MustCompile(`^/(approve/[A-Z0-9]+)?$`)
)

const sessionCookie = "__Host-session"

func render(w http.ResponseWriter, status int, page string, data any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; frame-ancestors 'none'")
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
	mux.HandleFunc("GET /{$}", a.loggedIn(a.home))
	mux.HandleFunc("GET /link", a.loggedIn(a.link))
	mux.HandleFunc("POST /pair", a.loggedIn(a.pair))
	mux.HandleFunc("GET /approve/{id}", a.loggedIn(a.approvePage))
	mux.HandleFunc("POST /approve/{id}", a.loggedIn(a.approve))
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	next := r.PostFormValue("next")
	if !nextPath.MatchString(next) {
		next = "/"
	}
	if !a.passwordOK(r.PostFormValue("password")) {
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

func (a *app) home(w http.ResponseWriter, r *http.Request) {
	messages, chats, err := a.store.count(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	render(w, http.StatusOK, "home", map[string]any{
		"Paired": a.wa.Paired(), "Online": a.wa.Online(), "Problems": a.health.list(), "MCP": a.publicURL + "/mcp",
		"Messages": messages, "Chats": chats,
	})
}

func (a *app) link(w http.ResponseWriter, r *http.Request) {
	if a.wa.Paired() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	text, err := a.wa.QR()
	if err != nil {
		render(w, http.StatusBadGateway, "message", "Could not get a QR code: "+err.Error()+". Reload to try again.")
		return
	}
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Refresh", "5") // follows the changing code, and leaves for the start page once linked
	render(w, http.StatusOK, "link", map[string]any{
		"Image": template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())),
		"Error": a.wa.LastError(),
	})
}

func (a *app) pair(w http.ResponseWriter, r *http.Request) {
	code, err := a.wa.Pair(r.Context(), r.PostFormValue("phone"))
	if err != nil {
		render(w, http.StatusBadGateway, "message", "Could not get a code: "+err.Error())
		return
	}
	render(w, http.StatusOK, "code", code)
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
	risks, err := a.store.draftRisks(r.Context(), d)
	if err != nil {
		serverError(w, err)
		return
	}
	names, err := a.names(r.Context())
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
	if err := a.wa.Send(ctx, d.Chat, d.Text); err != nil {
		slog.Error("send failed", "err", err)
		if _, err := a.store.moveDraft(ctx, id, "sending", "failed"); err != nil {
			slog.Error("draft state not saved", "err", err)
		}
		render(w, http.StatusBadGateway, "message", "WhatsApp reported an error: "+err.Error()+". Check the chat on your phone before trying again.")
		return
	}
	if _, err := a.store.moveDraft(ctx, id, "sending", "sent"); err != nil {
		slog.Error("draft state not saved", "err", err)
	}
	render(w, http.StatusOK, "message", "Sent.")
}
