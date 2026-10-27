package picker

import (
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// cells is the terminal cells s takes, as ansi.StringWidth counts them. View
// measures lines every frame, and nearly all of them are printable ASCII,
// SGR colour sequences and the box and block glyphs the Picker draws, which
// ansi.StringWidth segments into graphemes one by one. cells counts those in
// a single pass and hands anything else (other escape sequences, control
// bytes, wide or combining characters, invalid UTF-8) to ansi.StringWidth, so
// it never disagrees with it.
func cells(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch b := s[i]; {
		case b >= 0x20 && b <= 0x7e:
			n++
		case b == 0x1b:
			// Only SGR, ESC [ parameters m, counts as zero cells here.
			j := i + 1
			if j >= len(s) || s[j] != '[' {
				return ansi.StringWidth(s)
			}
			j++
			for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
				j++
			}
			if j >= len(s) || s[j] != 'm' {
				return ansi.StringWidth(s)
			}
			i = j
		case b >= 0x80:
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError || !fastRune(r) {
				return ansi.StringWidth(s)
			}
			n++
			i += size - 1
		default:
			return ansi.StringWidth(s)
		}
	}
	return n
}

// fastRune reports whether r is a printable ASCII rune, the middle dot, or a
// box-drawing or block-element glyph: one cell each, never joined to its
// neighbours into a longer grapheme cluster. TestCellsFastRunesAreOneCell
// checks every one against ansi.StringWidth.
func fastRune(r rune) bool {
	return (r >= 0x20 && r <= 0x7e) || r == 0xb7 || (r >= 0x2500 && r <= 0x259f)
}
