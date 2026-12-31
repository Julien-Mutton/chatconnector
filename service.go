package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// service is everything that runs while the app is on.
type service struct {
	dir, exe string
	key      string // proves to the window server that a request comes from this user's app
	log      *logFile
	set      *settings
	store    *messageStore
	health   *health
	whatsapp *whatsapp
	tunnel   tunnel
	updates  updater
	blocked  *blockedCallbacks
	tickets  tickets
	exit     chan int
	gate     *gate
	speech   *speech
}

func newService(ctx context.Context, dir string, log *logFile) (*service, error) {
	s := &service{dir: dir, log: log, exit: make(chan int, 1), blocked: &blockedCallbacks{}}
	var err error
	if s.exe, err = os.Executable(); err != nil {
		return nil, err
	}
	if s.set, err = openSettings(dir); err != nil {
		return nil, err
	}
	if s.store, err = openStore(dir); err != nil {
		return nil, err
	}
	s.health = newHealth(func() string { return s.set.get().NtfyURL }, s.notifyHere)
	if s.whatsapp, err = newWhatsapp(ctx, dir, s.store, s.health, func() { s.stop(exitRestart) }); err != nil {
		return nil, err
	}
	s.speech = &speech{dir: filepath.Join(dir, "speech"), exe: s.exe, set: s.set, store: s.store}
	s.tunnel.state.Provider = "tailscale"
	if s.set.get().NgrokToken != "" {
		s.tunnel.state.Provider = "ngrok"
	}
	s.gate = &gate{set: s.set, send: s.whatsapp.SendSelf, account: s.whatsapp.Account}
	if s.key, err = loadKey(dir); err != nil {
		return nil, err
	}
	if autostartEnabled() { // the program may have been moved since
		if err := setAutostart(true, s.exe); err != nil {
			slog.Error("start with the computer not refreshed", "err", err)
		}
	}
	return s, nil
}

// openWindow shows the app window on the owner's screen. to is "" or "#" and a page.
func (s *service) openWindow(to string) error {
	return openWindow("http://" + adminAddr + "/open?ticket=" + s.tickets.issue() + to)
}

func (s *service) notifyHere(text, page string) {
	if s.set.get().Quiet {
		return
	}
	if err := s.showNotification(text, page); err != nil {
		slog.Error("notification not shown", "err", err)
	}
}

// showNotification opens page when it is clicked, or the app window when page is empty.
func (s *service) showNotification(text, page string) error {
	return notifyUser(text, page, func() {
		open := func() error { return s.openWindow("") }
		if page != "" {
			open = func() error { return openWindow(page) }
		}
		if err := open(); err != nil {
			slog.Error("window not opened", "err", err)
		}
	})
}

func (s *service) stop(code int) {
	select {
	case s.exit <- code:
	default:
	}
}

// runTunnel waits for a password: nothing goes online without one.
func (s *service) runTunnel(ctx context.Context) {
	for s.set.get().PasswordHash == "" {
		if pause(ctx, time.Second); ctx.Err() != nil {
			return
		}
	}
	site := func(publicURL string) http.Handler {
		return (&app{publicURL: publicURL, set: s.set, store: s.store, health: s.health, wa: s.whatsapp, blocked: s.blocked, gate: s.gate}).routes()
	}
	if token := s.set.get().NgrokToken; token != "" {
		s.tunnel.runNgrok(ctx, token, site)
		return
	}
	s.tunnel.run(ctx, s.dir, s.health, site)
}

// reconnectAfterSleep replaces the WhatsApp connection as soon as the device wakes up. It is dead by then,
// but the library would take minutes to notice.
func (s *service) reconnectAfterSleep(ctx context.Context) {
	for ctx.Err() == nil {
		before := time.Now().Round(0) // without the monotonic clock, which can stand still during sleep
		pause(ctx, 5*time.Second)
		if time.Now().Round(0).Sub(before) < time.Minute || !s.whatsapp.Paired() {
			continue
		}
		slog.Info("the device slept, reconnecting to WhatsApp")
		if err := s.whatsapp.Reconnect(); err != nil {
			slog.Warn("not reconnected yet", "err", err)
		}
	}
}

// watch checks everything once a minute. It restarts the server when WhatsApp stays
// down so long that the library's own reconnect loop has evidently given up.
func (s *service) watch(ctx context.Context) {
	lastOnline, publicFails, lastUpdateCheck := time.Now(), 0, time.Time{}
	for ; ctx.Err() == nil; pause(ctx, time.Minute) {
		if free, err := freeDisk(s.dir); err != nil {
			s.health.set("disk", "Cannot read disk usage: "+err.Error())
		} else if free < minFreeDisk {
			s.health.set("disk", "Less than 1 GB of disk space left. New messages will stop being saved when it runs out")
		} else {
			s.health.clear("disk")
		}

		switch {
		case !s.whatsapp.Paired():
			lastOnline = time.Now()
			s.health.clear("whatsapp") // the window and every AI reply already say it is not linked
		case s.whatsapp.Online():
			lastOnline = time.Now()
			s.health.clear("whatsapp")
		case time.Since(lastOnline) > restartAfter:
			s.stop(exitRestart)
		case time.Since(lastOnline) > alertAfter:
			s.health.set("whatsapp", "WhatsApp is disconnected; still retrying. Open ChatConnector to reconnect. "+s.whatsapp.LastError())
		}

		if err := s.gate.rememberOwner(false); err != nil {
			slog.Error("owner not saved", "err", err)
		}

		// Only an address that was online once can break; before that it is still being set up.
		if t := s.tunnel.get(); t.URL == "" || publicReachable(t.URL) {
			publicFails = 0
			s.health.clear("public")
		} else if publicFails++; publicFails >= maxPublicFails {
			s.health.set("public", "This device cannot open "+t.URL+". A new address can take about 15 minutes to work everywhere. "+t.Error)
		}

		if err := s.store.purge(); err != nil {
			s.health.set("db", "The message database is failing: "+err.Error())
		} else {
			s.health.clear("db")
		}

		if version != "dev" && time.Since(lastUpdateCheck) > 24*time.Hour {
			lastUpdateCheck = time.Now()
			if err := s.updates.check(ctx); err != nil {
				slog.Warn("update check failed", "err", err)
			}
		}
	}
}
