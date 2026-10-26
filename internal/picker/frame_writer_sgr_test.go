package picker

import (
	"strings"
	"testing"
)

// A Highlight such as plasma colours every rune with its own SGR sequence and
// resets once at the end. Rewriting that word must send the sequences once, as
// the row did: no reset and no accumulated colours repeated before each rune,
// which a terminal pays to parse.
func TestFrameWriterDoesNotRepeatStyleBetweenRunes(t *testing.T) {
	word := func(shift int) string {
		var b strings.Builder
		for i := 0; i < 12; i++ {
			b.WriteString("\x1b[38;2;" + string(rune('0'+(i+shift)%10)) + ";2;3m" + string(rune('a'+i)))
		}
		return b.String() + "\x1b[m"
	}
	row := func(shift int) string { return "left " + word(shift) + " right" }
	fw := newFrameWriter()
	fw.Write([]string{row(0)}, 40, 1)
	got := fw.Write([]string{row(1)}, 40, 1)
	if want := len(word(1)) + len("\x1b[1;6H") + len("\x1b[m"); len(got) > want {
		t.Errorf("rewriting the word wrote %d bytes (%q), the word itself is %d", len(got), got, len(word(1)))
	}
	if n := strings.Count(got, "\x1b[m"); n > 1 {
		t.Errorf("rewriting the word reset the style %d times, want at most once", n)
	}
}
