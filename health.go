package main

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	minFreeDisk    = 1 << 30
	alertAfter     = 5 * time.Minute
	restartAfter   = 30 * time.Minute
	maxPublicFails = 3
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

// health holds the current problems. Each one is pushed once when it starts
// and once when it ends, and every MCP reply carries the open ones.
type health struct {
	mu       sync.Mutex
	problems map[string]string
	ntfyURL  string
}

func newHealth(ntfyURL string) *health {
	return &health{problems: map[string]string{}, ntfyURL: ntfyURL}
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
	if h.ntfyURL == "" {
		return
	}
	resp, err := httpClient.Post(h.ntfyURL, "text/plain", strings.NewReader("whatsMCP: "+text))
	if err != nil {
		slog.Error("alert not delivered", "err", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		slog.Error("alert not delivered", "status", resp.Status)
	}
}

// watch checks everything once a minute. It calls restart when WhatsApp stays
// down so long that the library's own reconnect loop has evidently given up.
func (a *app) watch(dataDir, pingURL string, restart func()) {
	lastOnline, publicFails := time.Now(), 0
	for ; ; time.Sleep(time.Minute) {
		var fs syscall.Statfs_t
		if err := syscall.Statfs(dataDir, &fs); err != nil {
			a.health.set("disk", "Cannot read disk usage: "+err.Error())
		} else if fs.Bavail*uint64(fs.Bsize) < minFreeDisk {
			a.health.set("disk", "Less than 1 GB of disk space left. New messages will stop being saved when it runs out")
		} else {
			a.health.clear("disk")
		}

		switch {
		case !a.wa.Paired():
			lastOnline = time.Now()
			a.health.set("whatsapp", "WhatsApp is not linked. Open "+a.publicURL+" to link it")
		case a.wa.Online():
			lastOnline = time.Now()
			a.health.clear("whatsapp")
		case time.Since(lastOnline) > restartAfter:
			restart()
		case time.Since(lastOnline) > alertAfter:
			a.health.set("whatsapp", "WhatsApp is disconnected; still retrying. "+a.wa.LastError())
		}

		if publicReachable(a.publicURL) {
			publicFails = 0
			a.health.clear("public")
		} else if publicFails++; publicFails >= maxPublicFails {
			a.health.set("public", "AI apps cannot reach "+a.publicURL+". Check the tunnel (tailscale container)")
		}

		if err := a.store.purge(); err != nil {
			a.health.set("db", "The message database is failing: "+err.Error())
		} else {
			a.health.clear("db")
		}

		// Staying silent is the signal: the external monitor alerts when pings stop.
		if pingURL != "" && len(a.health.list()) == 0 {
			if resp, err := httpClient.Get(pingURL); err != nil {
				slog.Error("uptime ping failed", "err", err)
			} else {
				resp.Body.Close()
			}
		}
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
