package main

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
)

// The window (ui/app.js) uses the same file. {} stands for a part that changes, and {t} in the
// Portuguese text for one that is translated as well.
//
//go:embed ui/pt.json
var ptJSON []byte

// portuguese follows the setting. What AI apps read stays English.
var portuguese atomic.Bool

type phrase struct {
	english *regexp.Regexp
	to      string
}

var words = sync.OnceValues(func() (exact map[string]string, phrases []phrase) {
	if err := json.Unmarshal(ptJSON, &exact); err != nil {
		panic(err)
	}
	for english, to := range exact {
		if strings.Contains(english, "{}") {
			pattern := strings.ReplaceAll(regexp.QuoteMeta(english), `\{\}`, "(.+?)")
			phrases = append(phrases, phrase{regexp.MustCompile("(?s)^" + pattern + "$"), to})
		}
	}
	return exact, phrases
})

// tr gives a text in the owner's language, or as it is when there is no translation.
func tr(text string) string {
	if !portuguese.Load() {
		return text
	}
	text = strings.TrimSpace(text)
	exact, phrases := words()
	if to, ok := exact[text]; ok {
		return to
	}
	best, found := phrase{}, []string(nil)
	for _, p := range phrases {
		if parts := p.english.FindStringSubmatch(text); parts != nil && (found == nil || len(p.english.String()) > len(best.english.String())) {
			best, found = p, parts[1:]
		}
	}
	if found == nil {
		return text
	}
	return regexp.MustCompile(`\{t?\}`).ReplaceAllStringFunc(best.to, func(slot string) string {
		part := found[0]
		found = found[1:]
		if slot == "{t}" {
			return tr(part)
		}
		return part
	})
}
