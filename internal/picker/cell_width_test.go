package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// wideHost carries double-width characters (CJK, emoji) everywhere text is shown.
func wideHost() model.Host {
	h := tiledHost()
	h.Name = "サーバー日本語ホスト.example.com"
	h.Aliases = []string{"別名日本語.example.com", "🚀rocket🚀.example.com"}
	for i := range h.Sources {
		h.Sources[i].Source = "ソース" + h.Sources[i].Source
		h.Sources[i].Scope = "プロジェクト🚀"
		h.Sources[i].Labels = []string{"チーム=検索", "tier=🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀"}
		h.Sources[i].Attributes = map[string]string{"zone": "東京都千代田区丸の内一丁目", "名前": "値🚀値"}
	}
	return h
}

func TestViewNoLineIsWiderThanTheWidthInCellsForDoubleWidthText(t *testing.T) {
	h := wideHost()
	for width := 20; width <= 80; width++ {
		m := New(fixedHosts(h, h), "日本語🚀x")
		m.Footer = "stale: 日本語🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀"
		for _, caret := range []int{0, 3, 6} {
			m.Caret = caret
			for _, line := range strings.Split(m.View(width, 60), "\n") {
				if w := ansi.StringWidth(strip(line)); w > width {
					t.Fatalf("w=%d caret=%d: line is %d cells: %q", width, caret, w, strip(line))
				}
			}
		}
	}
}

func TestClipNeverSplitsADoubleWidthCharacter(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"日本語", 6, "日本語"},
		{"日本語", 5, "日本~"},
		{"日本語", 4, "日~"},
		{"日本語", 3, "日~"},
		{"日本語", 2, "~"},
		{"a日本語", 4, "a日~"},
		{"abc", 3, "abc"},
		{"abcd", 3, "ab~"},
	}
	for _, c := range cases {
		if got := clip(c.in, c.width); got != c.want {
			t.Errorf("clip(%q, %d) = %q, want %q", c.in, c.width, got, c.want)
		}
	}
}

func TestHighlightClipsByCellsAndKeepsMarksOnTheRightCharacters(t *testing.T) {
	marks := []bool{false, true, false, false}
	got := highlight("a日本語", marks, 6, HighlightUnderline, 0)
	if strip(got) != "a日本~" {
		t.Fatalf("got %q", strip(got))
	}
	if !strings.Contains(got, hlStyle.Render("日")) {
		t.Errorf("mark not on 日: %q", got)
	}
	if strings.Contains(got, hlStyle.Render("本")) {
		t.Errorf("mark leaked onto 本: %q", got)
	}
	if w := ansi.StringWidth(strip(highlight("日本語", []bool{false, false, false}, 4, HighlightUnderline, 0))); w > 4 {
		t.Errorf("width %d", w)
	}
}

func TestQueryLineKeepsTheCaretCellVisibleOnDoubleWidthText(t *testing.T) {
	const q = "日本語日本語日本語"
	n := len([]rune(q))
	for _, caret := range []int{0, 1, 4, n - 1, n} {
		m := New(fixedHosts(), q)
		m.CaretOn, m.Caret = true, caret
		first := strings.Split(m.View(20, 10), "\n")[0]
		if w := ansi.StringWidth(strip(first)); w > 20 {
			t.Fatalf("caret %d: query line is %d cells: %q", caret, w, strip(first))
		}
		want := " "
		if caret < n {
			want = string([]rune(q)[caret])
		}
		if !strings.Contains(first, lipgloss.NewStyle().Reverse(true).Render(want)) {
			t.Errorf("caret %d: caret cell %q not visible in %q", caret, want, first)
		}
	}
}
