package picker

import (
	"strings"
	"testing"
)

// The point of the writer is to send less than a full row: an unchanged frame
// sends nothing and one changed run sends about that run, not its row.
func TestFrameWriterSendsOnlyChangedRuns(t *testing.T) {
	row := func(rgb string) string {
		return strings.Repeat("a", 60) + "\x1b[38;2;" + rgb + "mX\x1b[m" + strings.Repeat("b", 60)
	}
	fw := newFrameWriter()
	if first := fw.Write([]string{row("1;2;3"), "second"}, 130, 2); first == "" {
		t.Fatal("the first frame wrote nothing")
	}
	if got := fw.Write([]string{row("1;2;3"), "second"}, 130, 2); got != "" {
		t.Errorf("an unchanged frame wrote %q", got)
	}
	got := fw.Write([]string{row("9;9;9"), "second"}, 130, 2)
	if got == "" || len(got) > 40 {
		t.Errorf("one changed run wrote %d bytes (%q), want a run's worth", len(got), got)
	}
}
