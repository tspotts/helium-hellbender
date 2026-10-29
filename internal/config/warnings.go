package config

import (
	"fmt"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// Warnings lists what is legal in the config but probably not what the user
// meant. A literal row label in a tile whose Filter key is a Built-in key is
// one: the Built-in key wins, so a Filter term cannot reach the row, though it
// still draws and a Free term still finds it. A label with a Template action
// inside it is not checked here, since what it renders is only known per Host;
// an action in front of the label, as in `{{ range .roles }}role={{ . }}`, is
// skipped over.
func (c *Config) Warnings() []string {
	var out []string
	for _, s := range c.Sources {
		if s.Tile == nil {
			continue
		}
		for _, line := range strings.Split(*s.Tile, "\n") {
			label, ok := literalLabel(line)
			if !ok || !search.ShadowedByBuiltin(label) {
				continue
			}
			out = append(out, fmt.Sprintf("source %q: row label %q is a Built-in key, which a Filter term reaches instead of the row", s.Name, label))
		}
	}
	return out
}

// literalLabel is the label of a tile line when the text before its first "="
// (one outside any {{ }}) is literal, once any actions in front of it are
// skipped. A line whose label has an action in it, or that has no "=", gives
// false.
func literalLabel(line string) (string, bool) {
	depth, start, tainted := 0, 0, false
	for i := 0; i < len(line); i++ {
		switch {
		case strings.HasPrefix(line[i:], "{{"):
			if depth == 0 && strings.TrimSpace(line[start:i]) != "" {
				tainted = true // an action after literal label text
			}
			depth++
			i++
		case strings.HasPrefix(line[i:], "}}") && depth > 0:
			depth--
			i++
			if depth == 0 {
				start = i + 1
			}
		case line[i] == '=' && depth == 0:
			label := strings.TrimSpace(line[start:i])
			if label == "" || tainted {
				return "", false
			}
			return label, true
		}
	}
	return "", false
}
