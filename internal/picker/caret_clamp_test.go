package picker

import "testing"

func outOfRangeCarets(n int) []int { return []int{-1, n + 1, 1 << 40} }

var allKeys = []Key{
	{Kind: KeyRune, Rune: 'x'}, {Kind: KeyBackspace}, {Kind: KeyDelete},
	{Kind: KeyLeft}, {Kind: KeyRight}, {Kind: KeyHome}, {Kind: KeyEnd},
	{Kind: KeyWordLeft}, {Kind: KeyWordRight},
	{Kind: KeyDeleteWord}, {Kind: KeyDeleteToStart}, {Kind: KeyDeleteToEnd},
}

func TestViewTreatsAnOutOfRangeCaretAsTheNearestEnd(t *testing.T) {
	const q = "web prod"
	n := len([]rune(q))
	for _, on := range []bool{true, false} {
		for _, w := range []int{80, 5} {
			for _, c := range outOfRangeCarets(n) {
				want := 0
				if c > 0 {
					want = n
				}
				ref := New(engine, q)
				ref.CaretOn, ref.Caret = on, want
				m := ref
				m.Caret = c
				if got, exp := m.View(w, 20), ref.View(w, 20); got != exp {
					t.Errorf("caret %d width %d on=%v: View differs from caret %d", c, w, on, want)
				}
			}
		}
	}
}

func TestUpdateClampsAnOutOfRangeCaretForEveryKey(t *testing.T) {
	const q = "web prod"
	n := len([]rune(q))
	for _, c := range outOfRangeCarets(n) {
		for _, k := range allKeys {
			m := New(engine, q)
			m.Caret = c
			got, _ := m.Update(k)
			if got.Caret < 0 || got.Caret > len([]rune(got.Query)) {
				t.Errorf("caret %d key %v: Caret %d outside [0,%d]", c, k, got.Caret, len([]rune(got.Query)))
			}
		}
	}
}
