package cli

import (
	"fmt"
	"io"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// outputMode is how an Exec shows what the Hosts print (ADR 0020).
type outputMode int

const (
	modeLine  outputMode = iota // "[label] line" for every line, the default
	modeGroup                   // a heading when output switches Host
)

// outputFlags are the flags that choose the output mode. The mode and the
// flags that do not go together are decided here and nowhere else: --join
// (-j, not with -g) and -a (line mode only) add their checks to mode.
type outputFlags struct {
	group bool
}

// mode is the output mode the flags ask for, or an error naming the flags that
// cannot be used together.
func (f outputFlags) mode() (outputMode, error) {
	if f.group {
		return modeGroup, nil
	}
	return modeLine, nil
}

// lineHandler returns what shows each line a Host prints in mode; it is the
// runner's OnLine, so calls never overlap and each gets one whole line.
func (a *app) lineHandler(mode outputMode) func(runner.Line) {
	if mode == modeGroup {
		return (&groupPresenter{out: a.out, err: a.err}).line
	}
	return a.printLine
}

// groupPresenter is group mode. Lines are shown as they arrive, and a heading
// goes before a line whenever its Host is not the Host of the line shown last,
// so a Host's lines read together as long as it is the only one printing. A
// line is the unit: the runner hands over a line only once its newline (or the
// end of the process) has arrived, so a heading never lands inside a line.
type groupPresenter struct {
	out, err io.Writer
	last     string // the label of the line shown last; "" before the first
}

func (g *groupPresenter) line(l runner.Line) {
	// A label is a Host's name, never empty, so "" means nothing was shown yet.
	if l.Label != g.last {
		g.last = l.Label
		fmt.Fprintf(g.out, "==> %s <==\n", l.Label)
	}
	// The heading is always on stdout; the line goes to the stream it came
	// from, so a terminal shows them in the order they arrived.
	w := g.out
	if l.Stream == runner.Stderr {
		w = g.err
	}
	fmt.Fprintf(w, "%s\n", l.Text)
}
