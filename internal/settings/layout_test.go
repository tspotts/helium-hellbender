package settings

import (
	"strings"
	"testing"
)

func TestEveryLayoutNameResolvesAndEveryLayoutHasAName(t *testing.T) {
	names := LayoutNames()
	if len(names) == 0 {
		t.Fatal("no layout names")
	}
	for _, name := range names {
		l, err := ParseLayout(name)
		if err != nil {
			t.Errorf("ParseLayout(%q): %v", name, err)
			continue
		}
		if l.String() != name {
			t.Errorf("ParseLayout(%q).String() = %q", name, l.String())
		}
	}
	// Every value up to the end of the list has a name that parses back to it.
	for l := Layout(0); l < layoutCount; l++ {
		if l.String() == "" {
			t.Errorf("Layout %d has no name", l)
			continue
		}
		back, err := ParseLayout(l.String())
		if err != nil || back != l {
			t.Errorf("Layout %d: name %q parses to %d, %v", l, l.String(), back, err)
		}
	}
	if len(names) != int(layoutCount) {
		t.Errorf("%d names for %d Layouts", len(names), layoutCount)
	}
}

func TestLayoutNamesAndDefault(t *testing.T) {
	if got := strings.Join(LayoutNames(), ","); got != "stacked,side-by-side,auto" {
		t.Errorf("names = %s", got)
	}
	if DefaultLayout != LayoutStacked || DefaultLayout.String() != "stacked" {
		t.Errorf("default = %v", DefaultLayout)
	}
}

func TestParseLayoutRejectsAnUnknownNameInTheStandardWording(t *testing.T) {
	_, err := ParseLayout("sideways")
	want := `picker_layout: unknown layout "sideways" (want stacked, side-by-side or auto)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}
