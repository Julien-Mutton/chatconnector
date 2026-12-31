package main

import (
	"net/http"
	"strings"

	"tailscale.com/ipn/localapi"
)

// Tailscale leaves this call out on Android, although the rest of its certificate code is there.
// Without it the public address has no certificate and refuses every connection.
func init() {
	localapi.Register("cert/", func(h *localapi.Handler, w http.ResponseWriter, r *http.Request) {
		pair, err := h.LocalBackend().GetCertPEM(r.Context(), strings.TrimPrefix(r.URL.Path, "/localapi/v0/cert/"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Write(pair.KeyPEM) // the client expects the key first
		w.Write(pair.CertPEM)
	})
}
