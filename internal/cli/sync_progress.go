package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

const progressBarWidth = 24

// syncProgress draws a foreground Sync on a terminal: one line per Scope as
// it finishes, with a bar pinned underneath. Its callers serialize calls.
type syncProgress struct {
	w       io.Writer
	planned int
	done    int
}

func (p *syncProgress) update(ev model.Progress) {
	p.planned += ev.Planned
	if ev.Scope.Scope != "" {
		p.done++
		p.clearBar()
		mark, note := "✓", fmt.Sprintf("%d hosts", len(ev.Scope.Observations))
		switch ev.Scope.Status {
		case model.StatusFailed:
			mark, note = "✗", ev.Scope.Err
		case model.StatusPartial:
			mark, note = "!", ev.Scope.Err
		}
		fmt.Fprintf(p.w, "%s %-10s %-20s %s\n", mark, ev.Source, ev.Scope.Scope, note)
	}
	p.drawBar()
}

// finish removes the bar so the report lines follow the log.
func (p *syncProgress) finish() { p.clearBar() }

func (p *syncProgress) clearBar() { fmt.Fprint(p.w, "\r\x1b[K") }

func (p *syncProgress) drawBar() {
	total := max(p.planned, p.done, 1)
	fill := progressBarWidth * p.done / total
	fmt.Fprintf(p.w, "\r\x1b[K%s%s %3d%%  %d/%d",
		strings.Repeat("█", fill), strings.Repeat("░", progressBarWidth-fill), 100*p.done/total, p.done, total)
}
