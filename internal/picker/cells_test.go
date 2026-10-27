package picker

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// cells is the width View measures every frame, so it must agree with
// ansi.StringWidth on every input; it only exists to be cheaper on the text
// View itself draws.

func TestCellsMatchesStringWidth(t *testing.T) {
	for _, s := range []string{
		"",
		"dbpaymentsshard001a.us-central1-a.c.etsy-vitess-prod.internal",
		"\x1b[m",
		"\x1b[38;2;61;219;217;1mpay\x1b[38;2;67;184;231mm\x1b[m",
		"▌ \x1b[1mname\x1b[m",
		" │ ╭──╮ ▏█▀▄ · ",
		"~",
		"界 wide",       // double width: the fallback must count 2
		"é combining", // zero-width mark joins the base
		"👩‍💻 zwj",      // cluster: not the sum of its runes
		"tab\there",
		"\x1b]0;title\x07x", // OSC, not SGR
		"\x1b[",             // truncated sequence
		"\x1b[38;2;1;2;3",   // sequence with no final byte
		"a\x1bb",            // ESC not followed by [
		"bad \xff utf8",
		"\x1b[2Kerase",
	} {
		if got, want := cells(s), ansi.StringWidth(s); got != want {
			t.Errorf("cells(%q) = %d, ansi.StringWidth = %d", s, got, want)
		}
	}
}

// Every rune the fast path counts as one cell without asking ansi must be one
// cell to ansi too; the fast path's own table is the thing under test here.
func TestCellsFastRunesAreOneCell(t *testing.T) {
	for r := rune(0x20); r <= 0x2600; r++ {
		if !fastRune(r) {
			continue
		}
		if w := ansi.StringWidth(string(r)); w != 1 {
			t.Errorf("fastRune(%U) but ansi.StringWidth = %d", r, w)
		}
	}
	for _, r := range "│▌─╭╮╯╰ ·~" {
		if !fastRune(r) {
			t.Errorf("fastRune(%q) = false: View draws it every frame", r)
		}
	}
}

func TestCellsRandomStrings(t *testing.T) {
	alphabet := []string{"a", "Z", "0", " ", "~", "m", "[", ";", "\x1b", "\x1b[", "\x1b[1m", "\x1b[38;2;1;2;3m", "\x1b[m",
		"│", "▌", "·", "界", "e", "́", "👩", "\u200d", "\t", "\x07", "\xff", "é"}
	rng := rand.New(rand.NewSource(283))
	for i := 0; i < 20000; i++ {
		var b strings.Builder
		for n := rng.Intn(12); n > 0; n-- {
			b.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		s := b.String()
		if got, want := cells(s), ansi.StringWidth(s); got != want {
			t.Fatalf("cells(%q) = %d, ansi.StringWidth = %d", s, got, want)
		}
	}
}

func TestCellsASCIIDoesNotAllocate(t *testing.T) {
	s := "\x1b[38;2;61;219;217;1mpay\x1b[m ments │ ▌"
	if n := testing.AllocsPerRun(100, func() { cells(s) }); n != 0 {
		t.Errorf("cells allocated %v times on text View draws; the fast path should allocate nothing", n)
	}
}
