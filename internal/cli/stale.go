package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/mattn/go-isatty"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// isTerminal reports whether w is a terminal; a variable so tests can fake it.
var isTerminal = func(w io.Writer) bool {
	// A writer that wraps another says so with Unwrap (see guardOutput).
	for {
		u, ok := w.(interface{ Unwrap() io.Writer })
		if !ok {
			break
		}
		w = u.Unwrap()
	}
	f, ok := w.(*os.File)
	return ok && isatty.IsTerminal(f.Fd())
}

// warnStale prints the one-line stale warning: stderr TTY only, never with
// --json (callers skip it), and silenced by warn_stale = false.
func (a *app) warnStale(loaded loadResult) {
	if !a.cfg.Settings.WarnStale || !isTerminal(a.err) {
		return
	}
	if loaded.warning != "" {
		fmt.Fprintf(a.err, "hh: warning: %s\n", loaded.warning)
	}
}

// markStale flags provenance whose Scope is Stale, wherever it appears.
func markStale(hosts []model.Host, stale func(model.ScopeKey) bool) {
	for i := range hosts {
		h := &hosts[i]
		for j := range h.Sources {
			h.Sources[j].Stale = stale(model.ScopeKey{Source: h.Sources[j].Source, Scope: h.Sources[j].Scope})
		}
	}
}
