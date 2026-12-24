package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// outputMode is how an Exec shows what the Hosts print (ADR 0020).
type outputMode int

const (
	modeLine  outputMode = iota // "[label] line" for every line, the default
	modeGroup                   // a heading when output switches Host
	modeJoin                    // one report after the run: Hosts grouped by identical Results
)

// outputFlags are the flags that choose the output mode. The mode and the
// flags that do not go together are decided here and nowhere else: -g and -j
// exclude each other, -a (line mode only) and --one-per-line and --diff (join
// mode only) add their checks to mode.
type outputFlags struct {
	group, join bool
	anonymous   bool // -a: no label in front of a line, line mode only
	onePerLine  bool // --one-per-line: the Hosts of a group stay a list on a terminal, join mode only
	diff        bool // --diff: show a group's stdout as a diff against the biggest group's, join mode only
}

// mode is the output mode the flags ask for, or an error naming the flags that
// cannot be used together.
func (f outputFlags) mode() (outputMode, error) {
	if f.group && f.join {
		return 0, errors.New("exec: -g/--group and -j/--join cannot be used together")
	}
	if f.anonymous && f.group {
		return 0, errors.New("exec: -a/--anonymous cannot be used with -g/--group: only line mode has a label to hide")
	}
	if f.anonymous && f.join {
		return 0, errors.New("exec: -a/--anonymous cannot be used with -j/--join: only line mode has a label to hide")
	}
	if !f.join {
		if f.onePerLine {
			return 0, errors.New("exec: --one-per-line needs -j/--join: only the Joined output lists Hosts")
		}
		if f.diff {
			return 0, errors.New("exec: --diff needs -j/--join: only the Joined output groups Hosts to compare")
		}
	}
	if f.group {
		return modeGroup, nil
	}
	if f.join {
		return modeJoin, nil
	}
	return modeLine, nil
}

// presenter shows what an Exec's Hosts print. attach points the runner's
// options at it, and finish is called with the Results once every Host has
// ended: line and group mode have shown everything by then, and Joined output
// prints its whole report.
type presenter interface {
	attach(*runner.Options)
	finish([]runner.Result)
}

// presenter returns what shows the output of an Exec in mode.
func (a *app) presenter(mode outputMode, f outputFlags) presenter {
	switch mode {
	case modeGroup:
		return &groupPresenter{out: a.out, err: a.err, outInk: a.outInk, errInk: a.errInk}
	case modeJoin:
		return newJoinPresenter(a.out, a.outInk, joinLayout{width: a.outWidth, onePerLine: f.onePerLine, diff: f.diff})
	}
	return linePresenter{a, f.anonymous}
}

// linePresenter is line mode: see printLine.
type linePresenter struct {
	a         *app
	anonymous bool // print no label
}

// attach makes each line a Host prints the runner's OnLine, so calls never
// overlap and each gets one whole line.
func (p linePresenter) attach(o *runner.Options) {
	o.OnLine = func(l runner.Line) { p.a.printLine(l, p.anonymous) }
}
func (linePresenter) finish([]runner.Result) {}

// groupPresenter is group mode. Lines are shown as they arrive, and a heading
// goes before a line whenever its Host is not the Host of the line shown last,
// so a Host's lines read together as long as it is the only one printing. Hosts
// are told apart by position, not by label: two Hosts can have one name. A
// line is the unit: the runner hands over a line only once its newline (or the
// end of the process) has arrived, so a heading never lands inside a line.
type groupPresenter struct {
	out, err       io.Writer
	outInk, errInk ink    // what paints each of the two
	last           string // the label of the line shown last; "" before the first
	lastJob        int    // the position of the Host of the line shown last
}

func (g *groupPresenter) attach(o *runner.Options) { o.OnLine = g.line }
func (*groupPresenter) finish([]runner.Result)     {}

func (g *groupPresenter) line(l runner.Line) {
	// A label is a Host's name, never empty, so "" means nothing was shown yet.
	if l.Label != g.last || l.Job != g.lastJob {
		g.last, g.lastJob = l.Label, l.Job
		fmt.Fprintln(g.out, g.outInk.paint(cyan, "==> "+l.Label+" <=="))
	}
	// The heading is always on stdout; the line goes to the stream it came
	// from, so a terminal shows them in the order they arrived.
	w, k := g.out, g.outInk
	if l.Stream == runner.Stderr {
		w, k = g.err, g.errInk
	}
	fmt.Fprintf(w, "%s\n", k.stream(l.Stream, l.Text))
}
