package cli

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/picker"
)

func TestSearchCommandQuotesATermOnlyWhenTheShellNeedsIt(t *testing.T) {
	for _, c := range []struct{ query, want string }{
		{"", "hh search"},
		{"   ", "hh search"},
		{"web", "hh search web"},
		{"env:prod web", "hh search env:prod web"},
		{"  env:prod   web  ", "hh search env:prod web"},
		{"policy_name=counter-cache", "hh search policy_name=counter-cache"},
		{"!env:prod", "hh search '!env:prod'"},
		{"env:*", "hh search 'env:*'"},
		{"env:prod$", "hh search 'env:prod$'"},
		{"env:*$", "hh search 'env:*$'"},
		{"it's", `hh search 'it'\''s'`},
		{"~web", "hh search '~web'"},
		{"a;b", "hh search 'a;b'"},
		{"日本", "hh search '日本'"},
	} {
		if got := searchCommand(c.query); got != c.want {
			t.Errorf("searchCommand(%q) = %q, want %q", c.query, got, c.want)
		}
	}
}

// The Picker's search-command key prints the line on stdout and exits 0 with
// nothing on stderr: the exit is a success, not a cancel.
func TestPickerSearchCommandPrintsTheLine(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionSearchCommand, Query: "env:prod !web"}, nil
	})
	code, out, errs := connectWith("example")
	if code != ExitOK || out != "hh search env:prod '!web'\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestBareHhSearchCommandKeyPrintsTheLine(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionSearchCommand, Query: "web1"}, nil
	})
	code, out, _ := connectWith()
	if code != ExitOK || out != "hh search web1\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
}

// Cancelling still says so and exits 1.
func TestPickerCancelStillExitsOne(t *testing.T) {
	pickerEnv(t, cancelPicker)
	code, out, errs := connectWith("example")
	if code != ExitError || out != "" || errs == "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}
