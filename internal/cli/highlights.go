package cli

import (
	"fmt"

	"github.com/tspotts/helium-hellbender/internal/picker"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// cmdHighlights runs the hidden `hh __highlights`: one line per picker_highlight
// style, "NAME static" or "NAME animated", in docs order. scripts/demo/run.sh
// reads it to render one demo per style, so no script keeps a list of its own.
func (a *app) cmdHighlights() int {
	for _, name := range settings.HighlightNames() {
		h, err := settings.ParseHighlight(name)
		if err != nil {
			return a.fail(err)
		}
		motion := "static"
		if picker.Animated(h) {
			motion = "animated"
		}
		fmt.Fprintf(a.out, "%s %s\n", name, motion)
	}
	return ExitOK
}
