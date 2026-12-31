package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// printStatus writes the status report of a running Exec to stderr, in one
// write: the counts of the Hosts that are pending, running, finished and failed,
// then a line for each Host that is running with its Attempt and how long it has
// run (ADR 0020). There are no pids. Colour follows stderr, as the summary's does.
func (a *app) printStatus(r runner.Report) {
	k := a.errInk
	var b strings.Builder
	fmt.Fprintf(&b, "hh: status: %s pending, %s running, %s finished (%s failed)\n",
		k.paint(magenta, strconv.Itoa(r.Pending)), k.paint(magenta, strconv.Itoa(len(r.Active))),
		k.paint(magenta, strconv.Itoa(r.Finished)), k.paint(red, strconv.Itoa(r.Failed)))
	for _, h := range r.Active {
		fmt.Fprintf(&b, "  %s: attempt %d, %s\n", k.paint(cyan, h.Label), h.Attempt, elapsed(h.Elapsed))
	}
	fmt.Fprint(a.err, b.String())
}

// elapsed is d to a tenth of a second, as a person reads it: 400ms, 1.2s, 2m5s.
func elapsed(d time.Duration) string {
	d = d.Round(100 * time.Millisecond)
	if d >= time.Minute {
		return d.Round(time.Second).String()
	}
	return d.String()
}
