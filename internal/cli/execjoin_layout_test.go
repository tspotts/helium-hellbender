package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// opsText writes a diff as one line of "op text" words, to compare in a table.
func opsText(ops []diffOp) string {
	var parts []string
	for _, o := range ops {
		parts = append(parts, string(o.op)+o.text)
	}
	return strings.Join(parts, " ")
}

// A diff is the longest common subsequence of the lines: the lines both have are
// kept in order, and what only the first has is "-" and what only the second has
// is "+", the removed lines before the added where they meet.
func TestLineDiffKeepsTheLongestCommonSubsequence(t *testing.T) {
	for _, c := range []struct {
		name string
		a, b []string
		want string
	}{
		{"equal", []string{"a", "b"}, []string{"a", "b"}, " a  b"},
		{"one changed", []string{"a", "b", "c"}, []string{"a", "X", "c"}, " a -b +X  c"},
		{"one removed", []string{"a", "b", "c"}, []string{"a", "c"}, " a -b  c"},
		{"one added", []string{"a", "c"}, []string{"a", "b", "c"}, " a +b  c"},
		{"all different", []string{"a", "b"}, []string{"x", "y"}, "-a -b +x +y"},
		{"nothing before", nil, []string{"a"}, "+a"},
		{"nothing after", []string{"a"}, nil, "-a"},
		{"moved", []string{"a", "b", "c"}, []string{"b", "c", "a"}, "-a  b  c +a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := opsText(lineDiff(c.a, c.b)); got != c.want {
				t.Errorf("lineDiff(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
			}
		})
	}
}

// Columns are filled down and then across, each as wide as the longest name and
// two spaces, as many as fit, and a line ends with its last name, not with
// spaces.
func TestWriteColumnsFillsDownThenAcrossWithoutTrailingSpaces(t *testing.T) {
	names := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("web-%02d", i+1)
		}
		return out
	}
	for _, c := range []struct {
		name  string
		n     int
		width int
		want  string
	}{
		{"two columns of three", 5, 20, "web-01  web-04\nweb-02  web-05\nweb-03\n"},
		{"as many as fit", 5, 24, "web-01  web-03  web-05\nweb-02  web-04\n"},
		{"one line", 3, 80, "web-01  web-02  web-03\n"},
		{"narrower than a name is a column", 3, 4, "web-01\nweb-02\nweb-03\n"},
		{"a width of exactly one column", 3, 8, "web-01\nweb-02\nweb-03\n"},
		{"one name", 1, 80, "web-01\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			labels := names(c.n)
			var b strings.Builder
			writeColumns(&b, labels, labels, c.width)
			if b.String() != c.want {
				t.Errorf("writeColumns(%d names, width %d) =\n%q\nwant\n%q", c.n, c.width, b.String(), c.want)
			}
		})
	}
}

// A wide character takes two columns of the terminal, so a name with some is as
// wide as its cells, and the columns are as wide as the widest name.
func TestWriteColumnsCountsWideCharactersAsTwoColumns(t *testing.T) {
	labels := []string{"日本", "ab", "cd"}
	var b strings.Builder
	writeColumns(&b, labels, labels, 80)
	if want := "日本  ab    cd\n"; b.String() != want {
		t.Errorf("writeColumns = %q, want %q", b.String(), want)
	}
}

// capOf is a capture of a stream that was written s.
func capOf(s string) *capture {
	c := &capture{}
	if s != "" {
		c.Write([]byte(s))
	}
	return c
}

// groupOf is a group of n Hosts that all succeeded and printed stdout.
func groupOf(n int, stdout string) *joinGroup {
	g := &joinGroup{result: runner.Result{Kind: runner.Succeeded}, stdout: capOf(stdout), stderr: &capture{}}
	for i := range n {
		g.labels = append(g.labels, fmt.Sprintf("h%d", i))
	}
	return g
}

// The bar is the group's share of the run in tenths, rounded half up, and never
// empty: a Host in a run of 45 is a bar of 1, not nothing.
func TestIndexBarIsTheShareOfTheRunInTenthsAndNeverEmpty(t *testing.T) {
	for _, c := range []struct{ n, total, want int }{
		{43, 45, 10}, // 9.6
		{2, 45, 1},   // 0.4, but never nothing
		{1, 45, 1},
		{5, 10, 5},
		{1, 4, 3}, // 2.5 rounds up
		{1, 8, 1}, // 1.25
		{3, 8, 4}, // 3.75
		{1, 1, 10},
	} {
		j := &joinPresenter{layout: joinLayout{width: 80}}
		var b strings.Builder
		j.writeIndex(&b, []*joinGroup{groupOf(c.n, "x\n")}, c.total)
		if got := strings.Count(b.String(), "█"); got != c.want {
			t.Errorf("%d of %d: bar of %d, want %d (%q)", c.n, c.total, got, c.want, b.String())
		}
	}
}

// The counts are right-aligned and the statuses padded, so the columns line up
// whatever their width.
func TestIndexAlignsItsColumns(t *testing.T) {
	j := &joinPresenter{layout: joinLayout{width: 80}}
	failed := groupOf(2, "")
	failed.result = runner.Result{Kind: runner.Unreachable}
	var b strings.Builder
	j.writeIndex(&b, []*joinGroup{groupOf(43, "8.4\n"), failed}, 45)
	want := "  43  ██████████  exit 0       8.4\n" +
		"   2  █           unreachable  (no output)\n"
	if b.String() != want {
		t.Errorf("index:\n%s\nwant:\n%s", b.String(), want)
	}
}

// The preview is the first line of stdout, or of stderr when stdout is empty,
// with a note of the lines after it, cut to the room it has; characters that
// could move the cursor are blanks.
func TestPreviewIsTheFirstLineCutToTheRoom(t *testing.T) {
	j := &joinPresenter{layout: joinLayout{width: 80}}
	onStderr := groupOf(1, "")
	onStderr.stderr = capOf("oops\nmore\n")
	cut := groupOf(1, strings.Repeat("a\n", 300)) // 600 bytes: not cut by the display cap
	big := groupOf(1, "")
	big.stdout = capOf(strings.Repeat("0123456789abcdef\n", 1000)) // 17000 bytes: the display is cut
	for _, c := range []struct {
		name string
		g    *joinGroup
		room int
		want string
	}{
		{"nothing", groupOf(1, ""), 40, "(no output)"},
		{"one line", groupOf(1, "hello\n"), 40, "hello"},
		{"no final newline", groupOf(1, "hello"), 40, "hello"},
		{"a second line", groupOf(1, "hello\nworld\n"), 40, "hello (+1 line)"},
		{"many lines", cut, 40, "a (+299 lines)"},
		{"stderr when stdout is empty", onStderr, 40, "oops (+1 line)"},
		{"cut with an ellipsis", groupOf(1, "0123456789abcdefghij\n"), 10, "012345678…"},
		{"the note takes room too", groupOf(1, "0123456789abcdefghij\nx\n"), 24, "0123456789abc… (+1 line)"},
		{"never under ten columns", groupOf(1, "0123456789abcdefghij\n"), 3, "012345678…"},
		{"a blank first line", groupOf(1, "\nx\n"), 40, "(blank line) (+1 line)"},
		{"a tab is a blank", groupOf(1, "a\tb\n"), 40, "a b"},
		{"an escape is a blank", groupOf(1, "a\x1b[31mb\n"), 40, "a [31mb"},
		{"characters, not bytes", groupOf(1, "ééééééééééééé\n"), 10, "ééééééééé…"},
		{"wide characters take two columns", groupOf(1, "日本語日本語日本語\n"), 10, "日本語日…"},
		{"wide characters that fit are not cut", groupOf(1, "日本語\n"), 10, "日本語"},
		{"a cut display says more than it kept", big, 60, fmt.Sprintf("0123456789abcdef (+%d or more lines)", 8192/17-1)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := j.preview(c.g, c.room); got != c.want {
				t.Errorf("preview(room %d) = %q, want %q", c.room, got, c.want)
			}
		})
	}
}

// A diff is of what was kept whole: a stream that was cut, or that ends in the
// middle of a line, has a marker the diff cannot show, so it is shown as it is.
func TestWriteDiffIsSkippedWhereTheDisplayIsNotTheWholeStream(t *testing.T) {
	base := groupOf(2, "a\nb\nc\n")
	for _, c := range []struct {
		name   string
		stdout string
		want   bool
	}{
		{"changed", "a\nX\nc\n", true},
		{"the same", "a\nb\nc\n", false},
		{"nothing printed", "", false},
		{"ends without a newline", "a\nX\nc", false},
		{"cut by the display cap", strings.Repeat("line\n", 3000), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := &joinPresenter{layout: joinLayout{diff: true}}
			var b strings.Builder
			if got := j.writeDiff(&b, groupOf(1, c.stdout), base); got != c.want {
				t.Errorf("writeDiff = %v, want %v:\n%s", got, c.want, b.String())
			}
		})
	}
	t.Run("a base of one line", func(t *testing.T) {
		j := &joinPresenter{layout: joinLayout{diff: true}}
		if j.writeDiff(&strings.Builder{}, groupOf(1, "a\nX\n"), groupOf(2, "a\n")) {
			t.Error("diffed against a base of one line")
		}
	})
	t.Run("the base itself", func(t *testing.T) {
		j := &joinPresenter{layout: joinLayout{diff: true}}
		if j.writeDiff(&strings.Builder{}, base, base) {
			t.Error("diffed the biggest group against itself")
		}
	})
	t.Run("without --diff", func(t *testing.T) {
		j := &joinPresenter{}
		if j.writeDiff(&strings.Builder{}, groupOf(1, "a\nX\nc\n"), base) {
			t.Error("diffed without --diff")
		}
	})
	t.Run("a diff too big to make", func(t *testing.T) {
		long := strings.Repeat("a\n", 2500) // 5000 bytes each way: 6.25 million cells
		other := strings.Repeat("a\n", 2499) + "b\n"
		j := &joinPresenter{layout: joinLayout{diff: true}}
		if j.writeDiff(&strings.Builder{}, groupOf(1, other), groupOf(2, long)) {
			t.Error("diffed more cells than diffLimit")
		}
	})
}

// A blank line in a diff has no trailing space: a blank line that is added or
// removed is a bare "+" or "-", and one kept for context is a blank line.
func TestWriteDiffLeavesNoTrailingSpaceOnABlankLine(t *testing.T) {
	for _, c := range []struct {
		name, from, to, want string
	}{
		{"a blank line added", "a\nb\nc\n", "a\n\nc\n",
			"    a\n  - b\n  +\n    c\n"},
		{"a blank line kept for context", "a\nc\n\ny\n", "a\nc\n\nx\n",
			"    … 2 unchanged lines\n\n  - y\n  + x\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := &joinPresenter{layout: joinLayout{diff: true}}
			var b strings.Builder
			if !j.writeDiff(&b, groupOf(1, c.to), groupOf(2, c.from)) {
				t.Fatal("no diff")
			}
			want := "  compared with the biggest group (2 Hosts):\n" + c.want
			if b.String() != want {
				t.Errorf("got\n%q\nwant\n%q", b.String(), want)
			}
		})
	}
}

// Only a terminal has a width; a pipe, a buffer and a file have none.
func TestTerminalWidthIsZeroOffATerminal(t *testing.T) {
	if got := terminalWidth(&bytes.Buffer{}); got != 0 {
		t.Errorf("a buffer is %d columns wide", got)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if got := terminalWidth(w); got != 0 {
		t.Errorf("a pipe is %d columns wide", got)
	}
}

// On a terminal it is the terminal's width. Like TestWantsColourOnATerminal it
// needs a controlling terminal and is skipped without one; run it on a pty:
// script -q /dev/null go test -count=1 -run TestTerminalWidthOnATerminal ./internal/cli/
func TestTerminalWidthOnATerminal(t *testing.T) {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no controlling terminal")
	}
	defer tty.Close()
	got := terminalWidth(tty)
	if got <= 0 {
		t.Errorf("a terminal is %d columns wide", got)
	}
	t.Logf("the terminal is %d columns wide", got)
}

// A Host whose whole output is one blank line printed something: the index says
// it is a blank line, so the report shows one and does not drop the Host's text.
func TestWriteIndentedKeepsASoleBlankLine(t *testing.T) {
	var b strings.Builder
	writeIndented(&b, []byte("\n"), ink{}, runner.Stdout)
	if got := b.String(); got != "\n" {
		t.Errorf("got %q, want a blank line", got)
	}
}
