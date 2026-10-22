package search

import "unicode"

// TermAt is where the Term at the Caret starts and ends in query, as rune
// indexes; caret is a rune index and is clamped to the Query. This is the one
// rule for what a Term is: a whitespace-delimited run of characters.
//
// start skips the spaces before the Caret, then the run of non-space before
// those, so a Caret after a space belongs to the Term before it. end is the
// Caret moved forward over the rest of the Term it is inside: end == caret
// means the Caret is at the end of its Term (or in a gap between Terms).
func TermAt(query string, caret int) (start, end int) {
	r := []rune(query)
	caret = max(0, min(caret, len(r)))
	start = caret
	for start > 0 && unicode.IsSpace(r[start-1]) {
		start--
	}
	for start > 0 && !unicode.IsSpace(r[start-1]) {
		start--
	}
	end = caret
	for end < len(r) && !unicode.IsSpace(r[end]) {
		end++
	}
	return start, end
}
