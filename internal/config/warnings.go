package config

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// shadowWarnings lists the rows of s whose literal label becomes a Filter key
// that is also a Built-in key. The Built-in key wins, so a Filter term with
// that key never reaches the row (a Free term still finds it). A label that is
// itself a Template cannot be judged until it renders, so it is not checked.
// Only the warning lives here; what a Filter term does with the label is the
// search package's.
func shadowWarnings(s Source) []string {
	var out []string
	for _, r := range s.Rows {
		if r.Label == nil || strings.Contains(*r.Label, "{{") {
			continue
		}
		key := strings.Map(func(c rune) rune {
			if unicode.IsSpace(c) || c == ':' || c == '=' {
				return '_'
			}
			return c
		}, strings.ToLower(strings.TrimSpace(*r.Label)))
		if search.IsBuiltinKey(key) {
			out = append(out, fmt.Sprintf("source %q: row label %q is a Built-in Filter key and loses to it; the row still draws and a Free term finds it", s.Name, *r.Label))
		}
	}
	return out
}
