package cli

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// writeLog records each Write call on its own.
type writeLog struct{ writes []string }

func (w *writeLog) Write(p []byte) (int, error) {
	w.writes = append(w.writes, string(p))
	return len(p), nil
}

// Line mode writes a whole line, label and newline included, with one Write, so
// two lines can never be mixed in the middle however the writer behaves (a
// terminal, a pipe shared with another process). Nothing but this test pins it:
// the runner's serializing keeps the end-to-end tests green without it.
func TestPrintLineWritesLabelTextAndNewlineWithOneWrite(t *testing.T) {
	for _, c := range []struct {
		name      string
		line      runner.Line
		anonymous bool
		want      string
		onStderr  bool
	}{
		{"stdout", runner.Line{Label: "web-01", Stream: runner.Stdout, Text: "hello"}, false, "[web-01] hello\n", false},
		{"stderr", runner.Line{Label: "web-01", Stream: runner.Stderr, Text: "oops"}, false, "[web-01] oops\n", true},
		{"anonymous", runner.Line{Label: "web-01", Stream: runner.Stdout, Text: "hello"}, true, "hello\n", false},
		{"a long line", runner.Line{Label: "web-01", Stream: runner.Stdout, Text: strings.Repeat("x", 100_000)}, false, "[web-01] " + strings.Repeat("x", 100_000) + "\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut writeLog
			a := &app{out: &out, err: &errOut}
			a.printLine(c.line, c.anonymous)
			got, other := out.writes, errOut.writes
			if c.onStderr {
				got, other = other, got
			}
			if len(got) != 1 || got[0] != c.want {
				t.Errorf("writes = %d %.40q, want one write of %.40q", len(got), got, c.want)
			}
			if len(other) != 0 {
				t.Errorf("the other stream got %q", other)
			}
		})
	}
}
