package picker

import (
	"strconv"
	"strings"
)

// frameWriter turns the Picker's frames into the bytes that update a terminal
// from the previous frame to this one. It owns what bubbletea's renderer did
// for the Picker (#297): that renderer parsed every frame into cells and diffed
// them, which was over half of an Animated Highlight's CPU. Rows here are split
// into runs, the text between two SGR sequences, and only the runs that differ
// from the previous frame are rewritten.
type frameWriter struct {
	w, h int
	prev []frameRow
	next []frameRow // the rows being built, swapped with prev each frame
	out  strings.Builder
	cur  string // the SGR state the terminal is in once out has been written
	row  int    // where the terminal's cursor is, 1-based; 0 when unknown
	col  int    // 1-based
}

// frameRow is one row of a frame. When ok is false the row holds an escape
// sequence other than SGR, so it is written whole instead of run by run.
type frameRow struct {
	line  string
	runs  []frameRun
	width int
	ok    bool
}

// frameRun is text drawn at col (0-based) in the style the SGR sequences since
// the last reset set up.
type frameRun struct {
	col         int
	style, text string
}

func newFrameWriter() *frameWriter { return &frameWriter{} }

// Write returns the bytes that draw lines, w cells wide and h rows tall, over
// the previous frame. The first frame, and any frame at a new size, repaints
// the screen.
func (f *frameWriter) Write(lines []string, w, h int) string {
	if len(lines) > h {
		lines = lines[:h]
	}
	repaint := w != f.w || h != f.h || f.prev == nil
	f.out.Reset()
	f.cur, f.row, f.col = "", 0, 0
	if repaint {
		f.out.WriteString("\x1b[2J")
		f.prev = f.prev[:0]
	}
	f.next = f.next[:0]
	for i, line := range lines {
		var prev *frameRow
		if i < len(f.prev) {
			prev = &f.prev[i]
		}
		if prev != nil && prev.line == line {
			f.next = append(f.next, *prev)
			continue
		}
		f.next = append(f.next, f.parse(line))
		f.drawRow(i, &f.next[i], prev, w)
	}
	for i := len(lines); i < len(f.prev); i++ { // rows the new frame no longer has
		f.moveTo(i+1, 1)
		f.out.WriteString("\x1b[m\x1b[2K")
		f.cur = ""
	}
	if f.cur != "" {
		f.out.WriteString("\x1b[m")
	}
	f.w, f.h = w, h
	f.prev, f.next = f.next, f.prev
	return f.out.String()
}

// parse splits line into runs, or marks it not ok on the first escape sequence
// that is not SGR.
func (f *frameWriter) parse(line string) frameRow {
	r := frameRow{line: line, ok: true}
	style := ""
	start := 0
	flush := func(end int) {
		if end > start {
			text := line[start:end]
			r.runs = append(r.runs, frameRun{col: r.width, style: style, text: text})
			r.width += cells(text)
		}
	}
	for i := 0; i < len(line); i++ {
		if line[i] != 0x1b {
			continue
		}
		j := i + 1
		if j >= len(line) || line[j] != '[' {
			return frameRow{line: line, width: cells(line)}
		}
		j++
		for j < len(line) && line[j] >= 0x30 && line[j] <= 0x3f {
			j++
		}
		if j >= len(line) || line[j] != 'm' {
			return frameRow{line: line, width: cells(line)}
		}
		flush(i)
		if seq := line[i : j+1]; seq == "\x1b[m" || seq == "\x1b[0m" {
			style = ""
		} else {
			style += seq
		}
		start = j + 1
		i = j
	}
	flush(len(line))
	return r
}

// drawRow writes the parts of row i that differ from prev, the same row of the
// previous frame (nil when there was none).
func (f *frameWriter) drawRow(i int, row, prev *frameRow, w int) {
	if !row.ok || prev == nil || !prev.ok {
		f.moveTo(i+1, 1)
		f.out.WriteString("\x1b[m")
		f.out.WriteString(row.line)
		f.out.WriteString("\x1b[m")
		f.cur = ""
		f.advance(row.width, w)
		if row.width < w && prev != nil {
			f.out.WriteString("\x1b[K")
		}
		return
	}
	j := 0
	for _, run := range row.runs {
		for j < len(prev.runs) && prev.runs[j].col < run.col {
			j++
		}
		if j < len(prev.runs) && prev.runs[j] == run {
			continue
		}
		f.moveTo(i+1, run.col+1)
		if run.style != f.cur {
			// The terminal is in the state of the sequences sent since the last
			// reset, so a style that extends them needs only its new sequences.
			if strings.HasPrefix(run.style, f.cur) {
				f.out.WriteString(run.style[len(f.cur):])
			} else {
				f.out.WriteString("\x1b[m")
				f.out.WriteString(run.style)
			}
			f.cur = run.style
		}
		f.out.WriteString(run.text)
		f.advance(run.col+cells(run.text), w)
	}
	if row.width < prev.width && row.width < w { // the row got shorter
		f.moveTo(i+1, row.width+1)
		if f.cur != "" {
			f.out.WriteString("\x1b[m")
			f.cur = ""
		}
		f.out.WriteString("\x1b[K")
	}
}

// moveTo puts the cursor at row, col (1-based) unless it is already there.
func (f *frameWriter) moveTo(row, col int) {
	if f.row == row && f.col == col {
		return
	}
	f.out.WriteString("\x1b[")
	f.out.WriteString(strconv.Itoa(row))
	f.out.WriteByte(';')
	f.out.WriteString(strconv.Itoa(col))
	f.out.WriteByte('H')
	f.row, f.col = row, col
}

// advance records the cursor after text that ends at 0-based column end. At the
// last column a terminal leaves the cursor on it, wrap pending, so the position
// is unknown and the next write moves explicitly.
func (f *frameWriter) advance(end, w int) {
	if end >= w {
		f.row, f.col = 0, 0
		return
	}
	f.col = end + 1
}
