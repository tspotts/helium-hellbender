package settings

import (
	"strings"
	"testing"
)

// The order of the list is tested in internal/picker, which knows which styles
// are animated.
func TestHighlightNamesListEveryStyleOnce(t *testing.T) {
	got := HighlightNames()
	if len(got) != 51 {
		t.Errorf("%d highlight names, want 51", len(got))
	}
	seen := map[string]bool{}
	for _, name := range got {
		if seen[name] {
			t.Errorf("%s is listed twice", name)
		}
		seen[name] = true
	}
}

func TestEveryHighlightNameResolvesAndEveryValueHasAName(t *testing.T) {
	seen := map[Highlight]string{}
	for _, name := range HighlightNames() {
		h, err := ParseHighlight(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if h.String() != name {
			t.Errorf("%s resolves to a value named %q", name, h.String())
		}
		if prev, dup := seen[h]; dup {
			t.Errorf("%s and %s resolve to the same value", prev, name)
		}
		seen[h] = name
	}
	for h := HighlightUnderline; h < highlightCount; h++ {
		if h.String() == "" {
			t.Errorf("highlight value %d has no name", h)
		}
	}
	if len(seen) != int(highlightCount) {
		t.Errorf("%d names resolve, %d values", len(seen), highlightCount)
	}
	if Highlight(-1).String() != "" || highlightCount.String() != "" {
		t.Error("a value that is not a Highlight has a name")
	}
}

func TestHighlightDefaultIsUnderlineAndTheZeroValue(t *testing.T) {
	if DefaultHighlight != HighlightUnderline || (PickerOptions{}).Highlight != DefaultHighlight {
		t.Error("the default Highlight is not the zero value")
	}
}

func TestParseHighlightRejectsUnknownNameInTheStandardFormat(t *testing.T) {
	_, err := ParseHighlight("nonsense")
	names := HighlightNames()
	want := `picker_highlight: unknown style "nonsense" (want ` + strings.Join(names[:len(names)-1], ", ") + ` or wave)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v\nwant %s", err, want)
	}
}
