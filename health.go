package main

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	minFreeDisk    = 1 << 30
	alertAfter     = 2 * time.Minute
	restartAfter   = 30 * time.Minute
	maxPublicFails = 3
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

// health holds the current problems. Each one is pushed once when it starts
// and once when it ends, and every MCP reply carries the open ones.
type health struct {
	mu       sync.Mutex
	problems map[string]string
	ntfyURL  func() string
	local    func(text, page string) // shows it on this device; a click opens page
}

func newHealth(ntfyURL func() string, local func(text, page string)) *health {
	return &health{problems: map[string]string{}, ntfyURL: ntfyURL, local: local}
}

func (h *health) set(key, text string) {
	h.mu.Lock()
	_, open := h.problems[key]
	h.problems[key] = text
	h.mu.Unlock()
	if !open {
		h.notify("Problem: " + text)
	}
}

func (h *health) clear(key string) {
	h.mu.Lock()
	text, open := h.problems[key]
	delete(h.problems, key)
	h.mu.Unlock()
	if open {
		h.notify("Resolved: " + text)
	}
}

func (h *health) list() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []string{}
	for _, text := range h.problems {
		out = append(out, text)
	}
	slices.Sort(out)
	return out
}

func (h *health) notify(text string) {
	slog.Warn(text)
	h.local(tr(text), "")
	h.push(text, "")
}

// draftWaits leaves the name out of the push message, because that one passes through somebody else's server.
func (h *health) draftWaits(name, page string) {
	h.local(tr("A message to "+name+" waits for your approval"), page)
	h.push("A message waits for your approval", page)
}

func (h *health) push(text, page string) {
	to := h.ntfyURL()
	if to == "" {
		return
	}
	req, err := http.NewRequest(http.MethodPost, to, strings.NewReader("ChatConnector: "+tr(text)))
	if err != nil {
		slog.Error("alert not delivered", "err", err)
		return
	}
	if page != "" {
		req.Header.Set("Click", page)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Error("alert not delivered", "err", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		slog.Error("alert not delivered", "status", resp.Status)
	}
}

func publicReachable(publicURL string) bool {
	resp, err := httpClient.Get(publicURL + metadataPath)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
