package config

import (
	"fmt"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// Warnings lists what is legal in the config but probably not what the user
// meant. A literal row label in a tile whose Filter key is a Built-in key is
// one: the Built-in key wins, so a Filter term cannot reach the row, though it
// still draws and a Free term still finds it. A label written with a Template
// action is not checked here, since what it renders is only known per Host.
func (c *Config) Warnings() []string {
	var out []string
	for _, s := range c.Sources {
		if s.Tile == nil {
			continue
		}
		for _, line := range strings.Split(*s.Tile, "\n") {
			label, _, ok := strings.Cut(line, "=")
			if label = strings.TrimSpace(label); !ok || label == "" || strings.Contains(label, "{{") || !search.ShadowedByBuiltin(label) {
				continue
			}
			out = append(out, fmt.Sprintf("source %q: row label %q is a Built-in key, which a Filter term reaches instead of the row", s.Name, label))
		}
	}
	return out
}
