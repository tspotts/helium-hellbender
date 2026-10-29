package config

import (
	"fmt"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// Warnings lists what is legal in the config but probably not what the user
// meant. A literal row label whose Filter key is a Built-in key is one: the
// Built-in key wins, so a Filter term cannot reach the row, though it still
// draws and a Free term still finds it. A label written as a Template is not
// checked here, since what it renders is only known per Host.
func (c *Config) Warnings() []string {
	var out []string
	for _, s := range c.Sources {
		for _, r := range s.Rows {
			if r.Label == nil || strings.Contains(*r.Label, "{{") || !search.ShadowedByBuiltin(*r.Label) {
				continue
			}
			out = append(out, fmt.Sprintf("source %q: row label %q is a Built-in key, which a Filter term reaches instead of the row", s.Name, *r.Label))
		}
	}
	return out
}
