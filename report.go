package main

import (
	"fmt"
	"net/http"
	"regexp"
	"runtime"
	"strings"
)

const maxReport = 2500 // it travels in a link to GitHub, which has to stay below 8 kB

// private lists what a log line can tell about the owner or their contacts. The order matters.
var private = []struct {
	found *regexp.Regexp
	put   string
}{
	{regexp.MustCompile(`time=\d{4}-\d\d-\d\dT(\d\d:\d\d)\S* `), "$1 "},
	{regexp.MustCompile(`(?i)(/home/|/Users/|\\+Users\\+)[^/\\"]+`), "$1<user>"},
	{regexp.MustCompile(`[^\s"=<>/]+@[\w.-]+`), "<account>"},
	{regexp.MustCompile(`(?i)[\w.-]+\.(ts\.net|ngrok[\w-]*\.\w+|ntfy\.sh)[^\s"]*|ntfy\.sh/[^\s"]*`), "<address>"},
	{regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b|\[?[0-9a-fA-F]{0,4}(:[0-9a-fA-F]{0,4}){3,}\]?`), "<ip>"},
	{regexp.MustCompile(`\+?\d[\d ().-]{5,}\d`), "<number>"},
	{regexp.MustCompile(`\b[\w-]*\d[\w-]{11,}\b|\b[\w-]{24,}\b`), "<id>"},
}

func scrub(text string) string {
	for _, p := range private {
		text = p.found.ReplaceAllString(text, p.put)
	}
	return text
}

// report is what a public issue on GitHub gets: the version, the system and the newest problems.
func report(log string) string {
	head, out := fmt.Sprintf("ChatConnector %s, %s/%s\n", version, runtime.GOOS, runtime.GOARCH), ""
	lines := strings.Split(log, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if !strings.Contains(lines[i], "level=ERROR") && !strings.Contains(lines[i], "level=WARN") {
			continue
		}
		line := []rune(scrub(lines[i]))
		next := string(line[:min(len(line), 400)]) + "\n" + out
		if len(head)+len(next) > maxReport {
			break
		}
		out = next
	}
	return head + out
}

func (s *service) reportAPI(w http.ResponseWriter, r *http.Request) {
	text, err := s.log.tail(500)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": report(text)})
}
