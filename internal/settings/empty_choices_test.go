package settings

import (
	"strings"
	"testing"
)

func TestEveryEmptyChoicesNameResolvesAndEveryEmptyChoicesHasAName(t *testing.T) {
	names := EmptyChoicesNames()
	if len(names) == 0 {
		t.Fatal("no Empty Choice mode names")
	}
	for _, name := range names {
		e, err := ParseEmptyChoices(name)
		if err != nil {
			t.Errorf("ParseEmptyChoices(%q): %v", name, err)
			continue
		}
		if e.String() != name {
			t.Errorf("ParseEmptyChoices(%q).String() = %q", name, e.String())
		}
	}
	for e := EmptyChoices(0); e < emptyChoicesCount; e++ {
		if e.String() == "" {
			t.Errorf("EmptyChoices %d has no name", e)
			continue
		}
		back, err := ParseEmptyChoices(e.String())
		if err != nil || back != e {
			t.Errorf("EmptyChoices %d: name %q parses to %d, %v", e, e.String(), back, err)
		}
	}
	if len(names) != int(emptyChoicesCount) {
		t.Errorf("%d names for %d modes", len(names), emptyChoicesCount)
	}
}

func TestEmptyChoicesNamesAndDefault(t *testing.T) {
	if got := strings.Join(EmptyChoicesNames(), ","); got != "dim,hide,keep" {
		t.Errorf("names = %s", got)
	}
	if DefaultEmptyChoices != EmptyChoicesDim || DefaultEmptyChoices.String() != "dim" {
		t.Errorf("default = %v", DefaultEmptyChoices)
	}
	if (PickerOptions{}).EmptyChoices != DefaultEmptyChoices {
		t.Errorf("zero PickerOptions has %v, want the default", (PickerOptions{}).EmptyChoices)
	}
}

func TestParseEmptyChoicesRejectsAnUnknownNameInTheStandardWording(t *testing.T) {
	_, err := ParseEmptyChoices("fade")
	want := `picker_empty_choices: unknown mode "fade" (want dim, hide or keep)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}
