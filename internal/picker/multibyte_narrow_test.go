package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// Word moves and Ctrl-W on multi-byte text count characters, not bytes.
func TestWordEditingOnMultiByteText(t *testing.T) {
	for _, c := range []struct {
		name      string
		query     string
		caret     int
		key       KeyKind
		wantCaret int
		wantQuery string
	}{
		{"alt-b from the end, accents", "café déjà", 9, KeyWordLeft, 5, "café déjà"},
		{"alt-b mid-word, accents", "café déjà", 7, KeyWordLeft, 5, "café déjà"},
		{"alt-b at the start", "café déjà", 0, KeyWordLeft, 0, "café déjà"},
		{"alt-b skips the space before", "café déjà", 5, KeyWordLeft, 0, "café déjà"},
		{"alt-f from the start, accents", "café déjà", 0, KeyWordRight, 4, "café déjà"},
		{"alt-f mid-word, accents", "café déjà", 2, KeyWordRight, 4, "café déjà"},
		{"alt-f skips the space after", "café déjà", 4, KeyWordRight, 9, "café déjà"},
		{"alt-f at the end", "café déjà", 9, KeyWordRight, 9, "café déjà"},
		{"alt-b from the end, CJK", "日本語 検索", 6, KeyWordLeft, 4, "日本語 検索"},
		{"alt-b mid-query, CJK", "日本語 検索", 4, KeyWordLeft, 0, "日本語 検索"},
		{"alt-b mid-word, CJK", "日本語 検索", 2, KeyWordLeft, 0, "日本語 検索"},
		{"alt-f from the start, CJK", "日本語 検索", 0, KeyWordRight, 3, "日本語 検索"},
		{"alt-f mid-query, CJK", "日本語 検索", 3, KeyWordRight, 6, "日本語 検索"},
		{"alt-f at the end, CJK", "日本語 検索", 6, KeyWordRight, 6, "日本語 検索"},
		{"ctrl-w at the end, accents", "web café", 8, KeyDeleteWord, 4, "web "},
		{"ctrl-w mid-query, accents", "café déjà web", 9, KeyDeleteWord, 5, "café  web"},
		{"ctrl-w mid-term, accents", "café déjà", 7, KeyDeleteWord, 5, "café jà"},
		{"ctrl-w at the start", "café", 0, KeyDeleteWord, 0, "café"},
		{"ctrl-w at the end, CJK", "web 検索", 6, KeyDeleteWord, 4, "web "},
		{"ctrl-w mid-query, CJK", "日本語 検索 web", 6, KeyDeleteWord, 4, "日本語  web"},
		{"ctrl-w whole query, CJK", "日本語", 3, KeyDeleteWord, 0, ""},
		{"ctrl-w mid-term, CJK", "日本語", 2, KeyDeleteWord, 0, "語"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := New(engine, c.query)
			m.Caret = c.caret
			m = press(m, c.key)
			if m.Caret != c.wantCaret || m.Query != c.wantQuery {
				t.Errorf("query %q caret %d, want %q caret %d", m.Query, m.Caret, c.wantQuery, c.wantCaret)
			}
		})
	}
}

// promptLine is the View's first line without styling.
func promptLine(m Model, width int) string {
	return strip(strings.Split(m.View(width, 20), "\n")[0])
}

// The Query line at the minimum width (20, so 18 cells for the query) and
// narrower (View clamps to 20): the Caret cell is always inside the window.
// Single-width characters only; double-width is #74.
func TestQueryLineAtMinimumAndNarrowerWidths(t *testing.T) {
	const exact = "abcdefghijklmnopqr"            // 18: fills the window
	const long = "abcdefghijklmnopqrstuvwxyz0123" // 30
	const accents = "éèêëàâäôöûüçïîñ-éèêë"        // 20
	for _, c := range []struct {
		name  string
		query string
		caret int
		want  string
	}{
		{"empty query", "", 0, "❯  "},
		{"exact fit, caret at start", exact, 0, "❯ " + exact},
		{"exact fit, caret in the middle", exact, 9, "❯ " + exact},
		{"exact fit, caret at end scrolls one for the caret cell", exact, 18, "❯ bcdefghijklmnopqr "},
		{"long, caret at start", long, 0, "❯ abcdefghijklmnopqr"},
		{"long, caret in the middle", long, 15, "❯ abcdefghijklmnopqr"},
		{"long, caret just past the window", long, 18, "❯ bcdefghijklmnopqrs"},
		{"long, caret at end", long, 30, "❯ nopqrstuvwxyz0123 "},
		{"accents, caret at start", accents, 0, "❯ éèêëàâäôöûüçïîñ-éè"},
		{"accents, caret at end", accents, 20, "❯ ëàâäôöûüçïîñ-éèêë "},
	} {
		for _, width := range []int{20, 19, 10, 5, 1, 0, -3} {
			t.Run(c.name, func(t *testing.T) {
				m := New(engine, c.query)
				m.Caret = c.caret
				got := promptLine(m, width)
				if got != c.want {
					t.Errorf("width %d: got %q, want %q", width, got, c.want)
				}
				if w := lipgloss.Width(got); w > 20 {
					t.Errorf("width %d: prompt line is %d cells", width, w)
				}
				m.CaretOn = true
				cell := string([]rune(c.query + " ")[c.caret])
				if !strings.Contains(m.View(width, 20), lipgloss.NewStyle().Reverse(true).Render(cell)) {
					t.Errorf("width %d: caret cell not drawn", width)
				}
			})
		}
	}
}

// queryWindow itself, below what View allows: a room under one cell still
// shows the Caret cell.
func TestQueryWindowWithNoRoomStillShowsTheCaretCell(t *testing.T) {
	for _, room := range []int{1, 0, -5} {
		for caret, want := range []string{"a", "b", "c", " "} {
			m := New(engine, "abc")
			m.Caret = caret
			if got := m.queryWindow(room); got != want {
				t.Errorf("room %d caret %d: got %q, want %q", room, caret, got, want)
			}
		}
	}
}
