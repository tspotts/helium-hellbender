package settings

import (
	"strings"
	"testing"
)

// recordedHighlightNames is the recorded picker_highlight list, in docs order. It is
// written out so a rename or reorder in the module cannot pass by construction.
var recordedHighlightNames = []string{"underline", "amber", "pill", "orchid", "cyan", "sunset", "aurora", "ocean", "ember", "shimmer", "rainbow", "tide", "borealis", "lava", "pulse", "scanner", "sparkle", "matrix", "fire", "disco", "heartbeat", "glitch", "neon", "comet", "frost", "wave", "plasma", "lightning", "candle", "stardust", "ripple", "barber", "marquee", "synthwave", "toxic", "gilded", "cursor", "shuriken", "spinline", "blackhole", "fade", "pacman", "melt", "drip"}

func TestHighlightNamesAreTheDocumentedList(t *testing.T) {
	got := HighlightNames()
	if strings.Join(got, ",") != strings.Join(recordedHighlightNames, ",") {
		t.Errorf("HighlightNames = %v", got)
	}
	if len(got) != 42 {
		t.Errorf("%d highlight names, want 42", len(got))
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
	want := `picker_highlight: unknown style "nonsense" (want ` + strings.Join(recordedHighlightNames[:42], ", ") + ` or drip)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v\nwant %s", err, want)
	}
}
