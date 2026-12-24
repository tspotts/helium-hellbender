package cli

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// joinLayout is how the Joined output is laid out on the screen it is for.
type joinLayout struct {
	width      int  // columns of the terminal stdout is; 0 when it is not one
	onePerLine bool // --one-per-line: the Hosts of a group stay a list on a terminal
	diff       bool // --diff: a group's stdout is shown as a diff against the biggest group's
}

// columns is the width the report is laid out in: the terminal's, or
// defaultWidth when stdout is not one.
func (l joinLayout) columns() int {
	if l.width > 0 {
		return l.width
	}
	return defaultWidth
}

// inColumns reports whether the Hosts of a group may be set in columns. A
// terminal gets them (as `ls` does); anything else, which is read by a program
// or kept in a file, gets one Host to a line, and --one-per-line asks for that
// on a terminal too.
func (l joinLayout) inColumns() bool { return l.width > 0 && !l.onePerLine }

// barWidth is the width of the bar in the index: a group's share of the run,
// in tenths.
const barWidth = 10

// runeLen is the width of s in columns, which is right for the names and the
// text this report lays out. (It does not know of wide characters.)
func runeLen(s string) int { return utf8.RuneCountInString(s) }

// writeHeader writes a group's Hosts, how many of the run they are and their
// Result. They are one line when the group is one Host, or when columns are
// allowed and the names and the "(k of N), status" fit the width; otherwise the
// names are a block, in columns or a list, and that text is the line after it.
func (j *joinPresenter) writeHeader(b *strings.Builder, g *joinGroup, total int) {
	k, l := j.ink, j.layout
	status := joinStatus(g.result)
	count := func(n int) string { return k.paint(magenta, strconv.Itoa(n)) }
	trailer := fmt.Sprintf("(%s of %s), %s", count(len(g.labels)), count(total), k.result(g.result, status))
	plainTrailer := fmt.Sprintf("(%d of %d), %s", len(g.labels), total, status)

	names := make([]string, len(g.labels))
	oneLine := len(g.labels) - 1 + 1 + runeLen(plainTrailer) // the spaces between them, and before the trailer
	for i, label := range g.labels {
		names[i] = k.paint(cyan, label)
		oneLine += runeLen(label)
	}
	if len(g.labels) == 1 || (l.inColumns() && oneLine <= l.width) {
		b.WriteString(strings.Join(names, " ") + " " + trailer + "\n")
		return
	}
	if l.inColumns() {
		writeColumns(b, g.labels, names, l.width)
	} else {
		for _, n := range names {
			b.WriteString(n + "\n")
		}
	}
	b.WriteString(trailer + "\n")
}

// writeColumns sets names in columns as ls does: filled down and then across,
// every column as wide as the longest label and two spaces, as many columns as
// fit in width (one at least), and no spaces after the last name of a line.
// labels are the names as they read, which is how wide they are; names are
// what is written (painted).
func writeColumns(b *strings.Builder, labels, names []string, width int) {
	longest := 0
	for _, l := range labels {
		longest = max(longest, runeLen(l))
	}
	colWidth := longest + 2
	perLine := max(1, width/colWidth)
	rows := (len(labels) + perLine - 1) / perLine
	for r := range rows {
		for c := 0; c < perLine; c++ {
			i := c*rows + r
			if i >= len(labels) {
				break
			}
			b.WriteString(names[i])
			if (c+1)*rows+r < len(labels) { // another name follows on this line
				b.WriteString(strings.Repeat(" ", colWidth-runeLen(labels[i])))
			}
		}
		b.WriteByte('\n')
	}
}

// writeIndex writes a row for each group, in the order of the groups: how many
// Hosts, a bar for their share of the run, the status and the first line of
// what they printed, so a run with many groups can be read at a glance before
// the groups themselves.
func (j *joinPresenter) writeIndex(b *strings.Builder, groups []*joinGroup, total int) {
	k := j.ink
	countWidth, statusWidth := 0, 0
	for _, g := range groups {
		countWidth = max(countWidth, len(strconv.Itoa(len(g.labels))))
		statusWidth = max(statusWidth, runeLen(joinStatus(g.result)))
	}
	// What is left of the line for the preview: the indent, the count, the bar,
	// the status and the gaps between them.
	used := 2 + countWidth + 2 + barWidth + 2 + statusWidth + 2
	for _, g := range groups {
		n := len(g.labels)
		bar := max(1, (2*barWidth*n+total)/(2*total)) // 10*n/total, rounded half up
		status := joinStatus(g.result)
		fmt.Fprintf(b, "  %*d  %s%s  %s%s  ", countWidth, n,
			k.paint(magenta, strings.Repeat("█", bar)), strings.Repeat(" ", barWidth-bar),
			k.result(g.result, status), strings.Repeat(" ", statusWidth-runeLen(status)))
		b.WriteString(j.preview(g, j.layout.columns()-used) + "\n")
	}
}

// preview is the first line of what a group printed, on stdout or, when that is
// empty, on stderr, and a note of how many lines follow it; "(no output)" when it
// printed nothing. room is how many columns it may take, and at least 10 are
// taken however narrow the terminal.
func (j *joinPresenter) preview(g *joinGroup, room int) string {
	k := j.ink
	stream, c := runner.Stdout, g.stdout
	if c.n == 0 {
		stream, c = runner.Stderr, g.stderr
	}
	if c.n == 0 {
		return k.paint(dim, "(no output)")
	}
	shown, omitted := c.display()
	lines := strings.Split(strings.TrimSuffix(string(shown), "\n"), "\n")
	first := strings.Map(func(r rune) rune { // a tab or an escape would break the columns, or the terminal
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, lines[0])

	more := ""
	switch extra := len(lines) - 1; {
	case extra > 0 && omitted > 0: // the display was cut, so there are more than were kept
		more = fmt.Sprintf(" (+%d or more lines)", extra)
	case extra == 1:
		more = " (+1 line)"
	case extra > 1:
		more = fmt.Sprintf(" (+%d lines)", extra)
	}
	room = max(10, room-runeLen(more))
	if runeLen(first) > room {
		first = string([]rune(first)[:room-1]) + "…"
	}
	if first == "" {
		return k.paint(dim, "(blank line)") + k.paint(dim, more)
	}
	return k.stream(stream, first) + k.paint(dim, more)
}

// diffLimit is the most cells of the table lineDiff fills (the lines of one
// stream times the lines of the other), so a diff of long outputs is skipped and
// not slow. The display of a stream is 8 KiB, which is a few hundred lines.
const diffLimit = 1 << 22

// diffOp is one line of a diff: ' ' for a line both have, '-' for one only the
// first has, '+' for one only the second has.
type diffOp struct {
	op   byte
	text string
}

// lineDiff is the line diff that turns a into b: the longest common
// subsequence of the lines, with the lines only a has before the lines only b
// has where they meet.
func lineDiff(a, b []string) []diffOp {
	n, m := len(a), len(b)
	// common[i][j] is the length of the longest common subsequence of a[i:] and b[j:].
	common := make([][]int32, n+1)
	for i := range common {
		common[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		case common[i+1][j] >= common[i][j+1]:
			ops = append(ops, diffOp{'-', a[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{'-', a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{'+', b[j]})
	}
	return ops
}

// stdoutLines are the lines of a capture's display, and whether the display is
// all of the stream and ends with a newline, which a diff needs: a stream that
// was cut or that ends mid-line has a marker, and the marker is not a line.
func stdoutLines(c *capture) (lines []string, whole bool) {
	shown, omitted := c.display()
	if len(shown) == 0 || omitted > 0 || shown[len(shown)-1] != '\n' {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(string(shown), "\n"), "\n"), true
}

// writeDiff writes g's stdout as a diff against base's when --diff asks for it
// and there is something to compare, and reports whether it did. That is when g
// is not the biggest group itself, the biggest group's stdout is two lines or
// more, g printed some and not the same, and both were kept whole (the display
// is capped, and a diff of a cut stream would say what it does not know).
// Lines both have are shown only next to a line that differs, as context, and
// the runs between are counted.
func (j *joinPresenter) writeDiff(b *strings.Builder, g, base *joinGroup) bool {
	if !j.layout.diff || g == base || g.stdout.key() == base.stdout.key() {
		return false
	}
	from, okFrom := stdoutLines(base.stdout)
	to, okTo := stdoutLines(g.stdout)
	if !okFrom || !okTo || len(from) < 2 || len(from)*len(to) > diffLimit {
		return false
	}
	k := j.ink
	fmt.Fprintf(b, "  %s\n", k.paint(dim, fmt.Sprintf("compared with the biggest group (%d %s):", len(base.labels), plural(len(base.labels), "Host"))))
	ops := lineDiff(from, to)
	changed := func(i int) bool { return i >= 0 && i < len(ops) && ops[i].op != ' ' }
	for i := 0; i < len(ops); i++ {
		if !changed(i-1) && !changed(i) && !changed(i+1) {
			run := i
			for i < len(ops) && !changed(i-1) && !changed(i) && !changed(i+1) {
				i++
			}
			fmt.Fprintf(b, "  %s\n", k.paint(dim, fmt.Sprintf("  … %d unchanged %s", i-run, plural(i-run, "line"))))
			i--
			continue
		}
		op := ops[i]
		text := string(op.op) + " " + op.text
		if op.text == "" {
			text = string(op.op) // no trailing space on an empty line
		}
		switch op.op {
		case '-':
			fmt.Fprintf(b, "  %s\n", k.paint(red, text))
		case '+':
			fmt.Fprintf(b, "  %s\n", k.paint(green, text))
		case ' ':
			if op.text == "" {
				b.WriteByte('\n')
				continue
			}
			fmt.Fprintf(b, "  %s\n", k.paint(dim, "  "+op.text))
		}
	}
	return true
}
