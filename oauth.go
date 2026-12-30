package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

const (
	metadataPath = "/.well-known/oauth-protected-resource"

	codeTTL    = time.Minute
	accessTTL  = time.Hour
	refreshTTL = 180 * 24 * time.Hour
	sessionTTL = 12 * time.Hour
)

type grant struct {
	kind, client, redirect, challenge string
	expires                           time.Time
}

func randomToken() string { return rand.Text() }

// hash is keyed with the password, so changing the password revokes every token.
func (a *app) hash(token string) string {
	mac := hmac.New(sha256.New, []byte(a.password))
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *app) issue(ctx context.Context, g grant, ttl time.Duration) (string, error) {
	token := randomToken()
	_, err := a.store.db.ExecContext(ctx, `INSERT INTO tokens VALUES (?, ?, ?, ?, ?, ?)`,
		a.hash(token), g.kind, g.client, g.redirect, g.challenge, time.Now().Add(ttl).Unix())
	return token, err
}

func (a *app) lookup(ctx context.Context, kind, token string) (grant, error) {
	return scanGrant(a.store.db.QueryRowContext(ctx, `SELECT kind, client, redirect, challenge, expires FROM tokens
		WHERE hash = ? AND kind = ? AND expires > ?`, a.hash(token), kind, time.Now().Unix()))
}

// consume looks a single-use token up and deletes it in one statement.
func (a *app) consume(ctx context.Context, kind, token string) (grant, error) {
	return scanGrant(a.store.db.QueryRowContext(ctx, `DELETE FROM tokens WHERE hash = ? AND kind = ? AND expires > ?
		RETURNING kind, client, redirect, challenge, expires`, a.hash(token), kind, time.Now().Unix()))
}

func scanGrant(row *sql.Row) (g grant, err error) {
	var expires int64
	err = row.Scan(&g.kind, &g.client, &g.redirect, &g.challenge, &expires)
	g.expires = time.Unix(expires, 0)
	return
}

func (s *messageStore) purge() error {
	_, err := s.db.Exec(`DELETE FROM tokens WHERE expires < ?`, time.Now().Unix())
	return err
}

func (a *app) passwordOK(given string) bool {
	if subtle.ConstantTimeCompare([]byte(a.hash(given)), []byte(a.hash(a.password))) == 1 {
		return true
	}
	time.Sleep(time.Second)
	return false
}

// redirectAllowed is a fixed list because registration is open to the internet:
// any other callback would let a stranger's link collect the owner's login.
func redirectAllowed(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" {
		return false
	}
	switch {
	case u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"):
		return true
	case u.Scheme != "https":
		return false
	case u.Host == "claude.ai" || u.Host == "claude.com":
		return u.Path == "/api/mcp/auth_callback"
	case u.Host == "chatgpt.com":
		return u.Path == "/connector_platform_oauth_redirect" || strings.HasPrefix(u.Path, "/connector/oauth/")
	}
	return false
}

func (a *app) oauthRoutes(mux *http.ServeMux) {
	resource := auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               a.publicURL + "/mcp",
		AuthorizationServers:   []string{a.publicURL},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "whatsMCP",
	})
	mux.Handle(metadataPath, resource)
	mux.Handle(metadataPath+"/mcp", resource)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                         a.publicURL,
			"authorization_endpoint":                         a.publicURL + "/authorize",
			"token_endpoint":                                 a.publicURL + "/token",
			"registration_endpoint":                          a.publicURL + "/register",
			"response_types_supported":                       []string{"code"},
			"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":               []string{"S256"},
			"token_endpoint_auth_methods_supported":          []string{"none"},
			"authorization_response_iss_parameter_supported": true,
		})
	})
	mux.HandleFunc("POST /register", a.register)
	mux.HandleFunc("GET /authorize", a.authorizePage)
	mux.HandleFunc("POST /authorize", a.authorize)
	mux.HandleFunc("POST /token", a.token)
}

// register stores nothing: the redirect allowlist is what identifies a client,
// so a registration can neither expire nor fill the disk.
func (a *app) register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RedirectURIs []string `json:"redirect_uris"`
		ClientName   string   `json:"client_name,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		oauthError(w, "invalid_client_metadata", "body is not valid JSON")
		return
	}
	if len(req.RedirectURIs) == 0 {
		oauthError(w, "invalid_redirect_uri", "redirect_uris is required")
		return
	}
	for _, uri := range req.RedirectURIs {
		if !redirectAllowed(uri) {
			oauthError(w, "invalid_redirect_uri", "this server does not accept the callback "+uri)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  randomToken(),
		"client_id_issued_at":        time.Now().Unix(),
		"client_name":                req.ClientName,
		"redirect_uris":              req.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

type authorizeRequest struct {
	Client, Redirect, Challenge, State, Resource string
	Host, Error                                  string
}

func (a *app) parseAuthorize(r *http.Request) (authorizeRequest, error) {
	q := authorizeRequest{
		Client:    r.FormValue("client_id"),
		Redirect:  r.FormValue("redirect_uri"),
		Challenge: r.FormValue("code_challenge"),
		State:     r.FormValue("state"),
		Resource:  r.FormValue("resource"),
	}
	switch {
	case !redirectAllowed(q.Redirect):
		return q, errors.New("This app's callback address is not on the allowed list.")
	case q.Client == "" || r.FormValue("response_type") != "code":
		return q, errors.New("The sign-in request is incomplete.")
	case q.Challenge == "" || r.FormValue("code_challenge_method") != "S256":
		return q, errors.New("The app must use PKCE with S256.")
	case !a.resourceOK(q.Resource):
		return q, errors.New("The sign-in request is for a different server.")
	}
	u, err := url.Parse(q.Redirect)
	if err != nil {
		return q, err
	}
	q.Host = u.Host
	return q, nil
}

func (a *app) resourceOK(resource string) bool {
	resource = strings.TrimSuffix(resource, "/")
	return resource == "" || resource == a.publicURL || resource == a.publicURL+"/mcp"
}

func (a *app) authorizePage(w http.ResponseWriter, r *http.Request) {
	q, err := a.parseAuthorize(r)
	if err != nil {
		render(w, http.StatusBadRequest, "message", err.Error())
		return
	}
	render(w, http.StatusOK, "authorize", q)
}

func (a *app) authorize(w http.ResponseWriter, r *http.Request) {
	q, err := a.parseAuthorize(r)
	if err != nil {
		render(w, http.StatusBadRequest, "message", err.Error())
		return
	}
	if !a.passwordOK(r.PostFormValue("password")) {
		q.Error = "Wrong password."
		render(w, http.StatusUnauthorized, "authorize", q)
		return
	}
	code, err := a.issue(r.Context(), grant{kind: "code", client: q.Client, redirect: q.Redirect, challenge: q.Challenge}, codeTTL)
	if err != nil {
		serverError(w, err)
		return
	}
	u, err := url.Parse(q.Redirect)
	if err != nil {
		serverError(w, err)
		return
	}
	params := u.Query()
	params.Set("code", code)
	params.Set("iss", a.publicURL)
	if q.State != "" {
		params.Set("state", q.State)
	}
	u.RawQuery = params.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (a *app) token(w http.ResponseWriter, r *http.Request) {
	if !a.resourceOK(r.PostFormValue("resource")) {
		oauthError(w, "invalid_target", "unknown resource")
		return
	}
	var g grant
	var err error
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		g, err = a.consume(r.Context(), "code", r.PostFormValue("code"))
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if err == nil && (g.redirect != r.PostFormValue("redirect_uri") || g.challenge != base64.RawURLEncoding.EncodeToString(sum[:])) {
			err = sql.ErrNoRows
		}
	case "refresh_token":
		g, err = a.consume(r.Context(), "refresh", r.PostFormValue("refresh_token"))
	default:
		oauthError(w, "unsupported_grant_type", "use authorization_code or refresh_token")
		return
	}
	if errors.Is(err, sql.ErrNoRows) || err == nil && g.client != r.PostFormValue("client_id") {
		oauthError(w, "invalid_grant", "the code or refresh token is invalid or expired")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	access, err := a.issue(r.Context(), grant{kind: "access", client: g.client}, accessTTL)
	if err != nil {
		serverError(w, err)
		return
	}
	refresh, err := a.issue(r.Context(), grant{kind: "refresh", client: g.client}, refreshTTL)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(accessTTL.Seconds()),
		"refresh_token": refresh,
	})
}

func (a *app) verifyAccess(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	g, err := a.lookup(ctx, "access", token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, auth.ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	return &auth.TokenInfo{UserID: "owner", Expiration: g.expires}, nil
}

func oauthError(w http.ResponseWriter, code, description string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": code, "error_description": description})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
