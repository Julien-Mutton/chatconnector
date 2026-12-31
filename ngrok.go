package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.ngrok.com/ngrok/v2"
)

// ngrokToken accepts the bare token and the whole command that ngrok shows for copying.
func ngrokToken(pasted string) (string, error) {
	words := strings.Fields(pasted)
	if len(words) == 0 {
		return "", errors.New("Paste your ngrok authtoken first.")
	}
	return words[len(words)-1], nil
}

// ngrokListen opens the account's own address, which ngrok keeps the same.
func ngrokListen(ctx context.Context, token string, events ngrok.EventHandler) (ngrok.EndpointListener, error) {
	agent, err := ngrok.NewAgent(ngrok.WithAuthtoken(token), ngrok.WithEventHandler(events))
	if err != nil {
		return nil, err
	}
	return agent.Listen(ctx)
}

// ngrokError turns ngrok's answer, several lines with links, into one sentence.
func ngrokError(err error) error {
	text := strings.Join(strings.Fields(err.Error()), " ")
	for _, wrongToken := range []string{"ERR_NGROK_105", "ERR_NGROK_106", "ERR_NGROK_107"} {
		if strings.Contains(text, wrongToken) {
			return errors.New("ngrok does not accept this authtoken. Copy it again from your ngrok page.")
		}
	}
	return errors.New("ngrok: " + text)
}

// checkNgrok finds out whether ngrok accepts the token, before the working address is given up for it.
func checkNgrok(ctx context.Context, token string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	refused := make(chan error, 1)
	listener, err := ngrokListen(ctx, token, func(e ngrok.Event) {
		// The library would go on trying until the time is up.
		if lost, ok := e.(*ngrok.EventAgentDisconnected); ok && lost.Error != nil {
			select {
			case refused <- lost.Error:
				cancel()
			default:
			}
		}
	})
	if err == nil {
		return listener.Close()
	}
	select {
	case err = <-refused:
	default:
	}
	return ngrokError(err)
}

// runNgrok is the alternative to run for owners who do not want Tailscale. It never returns before ctx ends.
func (t *tunnel) runNgrok(ctx context.Context, token string, handler func(publicURL string) http.Handler) {
	t.set(func(s *tunnelState) { s.State = "starting" })
	for ; ctx.Err() == nil; pause(ctx, 10*time.Second) {
		listener, err := ngrokListen(ctx, token, t.ngrokEvent)
		if err != nil {
			t.fail(ngrokError(err))
			continue
		}
		publicURL := listener.URL().String()
		t.set(func(s *tunnelState) { s.State, s.URL, s.Error = "online", publicURL, "" })
		site := &http.Server{Handler: handler(publicURL), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second}
		t.fail(site.Serve(listener))
	}
}

// ngrokEvent follows the connection, which the library repairs by itself.
func (t *tunnel) ngrokEvent(e ngrok.Event) {
	switch e := e.(type) {
	case *ngrok.EventAgentDisconnected:
		if e.Error != nil {
			t.fail(ngrokError(e.Error))
		}
	case *ngrok.EventAgentConnectSucceeded:
		t.set(func(s *tunnelState) {
			if s.URL != "" {
				s.State, s.Error = "online", ""
			}
		})
	}
}
