package cli

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// on is an ink that paints; the zero ink does not.
var on = ink{on: true}

// A writer that is not a terminal is plain unless colour is forced; NO_COLOR
// beats a forced colour, and is any value that is not empty (no-color.org).
func TestWantsColour(t *testing.T) {
	for _, c := range []struct {
		name string
		env  []string
		want bool
	}{
		{"a writer that is not a terminal", nil, false},
		{"CLICOLOR_FORCE", []string{"CLICOLOR_FORCE=1"}, true},
		{"CLICOLOR_FORCE off", []string{"CLICOLOR_FORCE=0"}, false},
		{"NO_COLOR beats CLICOLOR_FORCE", []string{"CLICOLOR_FORCE=1", "NO_COLOR=1"}, false},
		{"NO_COLOR with a word for a value", []string{"CLICOLOR_FORCE=1", "NO_COLOR=yes"}, false},
		{"an empty NO_COLOR is not set", []string{"CLICOLOR_FORCE=1", "NO_COLOR="}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := wantsColour(&bytes.Buffer{}, c.env); got != c.want {
				t.Errorf("wantsColour = %v, want %v", got, c.want)
			}
		})
	}
}

// A terminal that has colour gets it, and NO_COLOR or a dumb terminal does not.
// It needs a terminal, so it is skipped where there is none (CI); a developer's
// `just check` runs it.
func TestWantsColourOnATerminal(t *testing.T) {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no controlling terminal")
	}
	defer tty.Close()
	for _, c := range []struct {
		name string
		env  []string
		want bool
	}{
		{"a colour terminal", []string{"TERM=xterm-256color"}, true},
		{"NO_COLOR", []string{"TERM=xterm-256color", "NO_COLOR=1"}, false},
		{"a dumb terminal", []string{"TERM=dumb"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := wantsColour(tty, c.env); got != c.want {
				t.Errorf("wantsColour = %v, want %v", got, c.want)
			}
		})
	}
}

// Empty text has no colour codes in it, and the zero ink paints nothing.
func TestInkPaintsOnlyTextAndOnlyWhenOn(t *testing.T) {
	if got := on.paint(red, ""); got != "" {
		t.Errorf("empty text painted as %q", got)
	}
	if got, want := on.paint(red, "x"), "\x1b[0;31mx\x1b[0m"; got != want {
		t.Errorf("paint = %q, want %q", got, want)
	}
	if got := (ink{}).paint(red, "x"); got != "x" {
		t.Errorf("the zero ink painted %q", got)
	}
}

// Colour is decided for each stream: with stdout on a terminal and stderr in a
// file, stdout's lines are coloured and stderr's are not. A line is still one
// Write, escape codes included, so two lines are never mixed.
func TestPrintLinePaintsEachStreamWithItsOwnInk(t *testing.T) {
	var out, errOut writeLog
	a := &app{out: &out, err: &errOut, outInk: on}
	a.printLine(runner.Line{Label: "web-01", Stream: runner.Stdout, Text: "hello"}, false)
	a.printLine(runner.Line{Label: "web-01", Stream: runner.Stderr, Text: "oops"}, false)
	if want := []string{"\x1b[0;36m[web-01]\x1b[0m \x1b[0;32mhello\x1b[0m\n"}; !slices.Equal(out.writes, want) {
		t.Errorf("stdout writes = %q, want %q", out.writes, want)
	}
	if want := []string{"[web-01] oops\n"}; !slices.Equal(errOut.writes, want) {
		t.Errorf("stderr writes = %q, want %q", errOut.writes, want)
	}
}

// Group mode: the heading is on stdout, so it has stdout's ink; a line has the
// ink of the stream it goes to.
func TestGroupPresenterPaintsTheHeadingWithStdoutsInk(t *testing.T) {
	var out, errOut bytes.Buffer
	g := &groupPresenter{out: &out, err: &errOut, outInk: on}
	g.line(runner.Line{Label: "web-01", Stream: runner.Stderr, Text: "oops"})
	if want := "\x1b[0;36m==> web-01 <==\x1b[0m\n"; out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
	if want := "oops\n"; errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

// The notes the report makes about what it left out are magenta, and their
// indent is not.
func TestJoinMarkersArePainted(t *testing.T) {
	var cut, bare capture
	cut.Write(bytes.Repeat([]byte("y"), displayCap+10))
	bare.Write([]byte("no newline"))
	var b strings.Builder
	writeStream(&b, &cut, on, runner.Stdout)
	writeStream(&b, &bare, on, runner.Stdout)
	got := b.String()
	for _, want := range []string{
		"  \x1b[0;35m... [truncated, 10 more bytes]\x1b[0m\n",
		"  \x1b[0;35m\\ No newline at end of output\x1b[0m\n",
		"  \x1b[0;32mno newline\x1b[0m\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report does not contain %q:\n%q", want, got)
		}
	}
}
