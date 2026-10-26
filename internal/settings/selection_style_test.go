package settings

import (
	"strings"
	"testing"
)

func TestEverySelectionStyleNameResolvesAndEverySelectionStyleHasAName(t *testing.T) {
	names := SelectionStyleNames()
	if len(names) == 0 {
		t.Fatal("no selection style names")
	}
	for _, name := range names {
		s, err := ParseSelectionStyle(name)
		if err != nil {
			t.Errorf("ParseSelectionStyle(%q): %v", name, err)
			continue
		}
		if s.String() != name {
			t.Errorf("ParseSelectionStyle(%q).String() = %q", name, s.String())
		}
	}
	for s := SelectionStyle(0); s < selectionStyleCount; s++ {
		if s.String() == "" {
			t.Errorf("SelectionStyle %d has no name", s)
			continue
		}
		back, err := ParseSelectionStyle(s.String())
		if err != nil || back != s {
			t.Errorf("SelectionStyle %d: name %q parses to %d, %v", s, s.String(), back, err)
		}
	}
	if len(names) != int(selectionStyleCount) {
		t.Errorf("%d names for %d styles", len(names), selectionStyleCount)
	}
}

func TestSelectionStyleNamesAndDefault(t *testing.T) {
	if got := strings.Join(SelectionStyleNames(), ","); got != "marker,bar,focus,tint,arrows" {
		t.Errorf("names = %s", got)
	}
	if DefaultSelectionStyle != SelectionStyleMarker || DefaultSelectionStyle.String() != "marker" {
		t.Errorf("default = %v", DefaultSelectionStyle)
	}
	if (PickerOptions{}).SelectionStyle != DefaultSelectionStyle {
		t.Errorf("zero PickerOptions has %v, want the default", (PickerOptions{}).SelectionStyle)
	}
}

func TestParseSelectionStyleRejectsAnUnknownNameInTheStandardWording(t *testing.T) {
	_, err := ParseSelectionStyle("glow")
	want := `picker_selection: unknown style "glow" (want marker, bar, focus, tint or arrows)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}
