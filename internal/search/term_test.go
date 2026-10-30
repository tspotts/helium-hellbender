package search_test

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// TermAt answers where the Term at the Caret starts and ends, as rune indexes.
// start skips spaces before the Caret, then the run of non-space before that,
// so a Caret after a space belongs to the Term before it. end is the Caret
// moved forward over the rest of the Term it is inside, so end == caret means
// the Caret is at the end of the Term.
func TestTermAt(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		caret      int
		start, end int
	}{
		{"empty query", "", 0, 0, 0},
		{"caret at end of free term", "web", 3, 0, 3},
		{"caret mid free term", "webserver", 3, 0, 9},
		{"colon filter term", "env:prod", 8, 0, 8},
		{"equals filter term", "env=prod", 8, 0, 8},
		{"filter term with no value yet", "env:", 4, 0, 4},
		{"caret just after the separator", "env:prod", 4, 0, 8},
		{"second term", "web env:pr", 10, 4, 10},
		{"caret after a space stays with the Term before it", "web ", 4, 0, 4},
		{"caret after several spaces", "web   env:p", 5, 0, 5},
		{"caret in the gap between terms", "a  b", 2, 0, 2},
		{"caret at the start of a later term", "a bcd", 2, 0, 5},
		{"multibyte runes", "héllo env:é", 11, 6, 11},
		{"caret before the first term", "web", 0, 0, 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start, end := search.TermAt(c.query, c.caret)
			if start != c.start || end != c.end {
				t.Fatalf("TermAt(%q, %d) = %d, %d; want %d, %d", c.query, c.caret, start, end, c.start, c.end)
			}
		})
	}
}

func TestTermAtClampsCaret(t *testing.T) {
	if start, end := search.TermAt("web", 99); start != 0 || end != 3 {
		t.Errorf("TermAt past the end = %d, %d; want 0, 3", start, end)
	}
	if start, end := search.TermAt("web", -1); start != 0 || end != 3 {
		t.Errorf("TermAt before the start = %d, %d; want 0, 3", start, end)
	}
}

// SplitTerm splits at the first separator, whichever it is, and a Filter term
// with no value yet still has a key.
func TestSplitTerm(t *testing.T) {
	cases := []struct {
		term, key, sep, value string
		ok                    bool
	}{
		{"web", "web", "", "", false},
		{"env:prod", "env", ":", "prod", true},
		{"env=prod", "env", "=", "prod", true},
		{"env:", "env", ":", "", true},
		{"env=", "env", "=", "", true},
		{"label:a=b", "label", ":", "a=b", true},
		{"label=a:b", "label", "=", "a:b", true},
		{":x", "", ":", "x", true},
	}
	for _, c := range cases {
		key, sep, value, ok := search.SplitTerm(c.term)
		if key != c.key || sep != c.sep || value != c.value || ok != c.ok {
			t.Errorf("SplitTerm(%q) = %q, %q, %q, %v; want %q, %q, %q, %v",
				c.term, key, sep, value, ok, c.key, c.sep, c.value, c.ok)
		}
	}
}
