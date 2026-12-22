package cli

import (
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/picker"
)

// splitPrompt reads the shell prompt line a Shell widget hands to hh: the
// Terms of a leading `hh search`, and whatever follows them (flags, a pipe).
func TestSplitPromptReadsTheTermsOfAnHhSearchLine(t *testing.T) {
	for _, c := range []struct {
		line  string
		terms []string
		rest  string
		ok    bool
	}{
		{"hh search web1", []string{"web1"}, "", true},
		{"  hh search web1  ", []string{"web1"}, "", true},
		{"hh search", nil, "", true},
		{"hh search env:prod '!web'", []string{"env:prod", "!web"}, "", true},
		{"hh search 'env:*' web", []string{"env:*", "web"}, "", true},
		{`hh search 'it'\''s'`, []string{"it's"}, "", true},
		{`hh search "a b"`, []string{"a b"}, "", true},
		{"hh search web | xargs -I{} ssh {} uptime", []string{"web"}, " | xargs -I{} ssh {} uptime", true},
		{"hh search web && echo done", []string{"web"}, " && echo done", true},
		{"hh search --long web", []string{"web"}, " --long", true},
		{"hh search web --json | jq .", []string{"web"}, " --json | jq .", true},
		{"hh search 'a|b' c", []string{"a|b", "c"}, "", true},
		{"ls -l", nil, "", false},
		{"hh", nil, "", false},
		{"hh sync", nil, "", false},
		{"hhx search web", nil, "", false},
		{"", nil, "", false},
	} {
		terms, rest, ok := splitPrompt(c.line)
		if ok != c.ok || !reflect.DeepEqual(terms, c.terms) || rest != c.rest {
			t.Errorf("splitPrompt(%q) = %q, %q, %v; want %q, %q, %v", c.line, terms, rest, ok, c.terms, c.rest, c.ok)
		}
	}
}

// `hh __pick terms` opens the Picker over terms even when they match a single
// Host (plain `hh terms` would connect), and prints the Search command.
func TestPickOpensThePickerSeededEvenForOneMatch(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionSearchCommand, Query: "db1"}, nil
	})
	code, out, errs := connectWith("__pick", "db1")
	if code != ExitOK || out != "hh search db1\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if got.Query != "db1" || len(got.Matches) != 1 {
		t.Errorf("Query %q with %d matches, want db1 with 1", got.Query, len(got.Matches))
	}
}

func TestPickOpensThePickerOverNoMatchAtAll(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionSearchCommand, Query: "nothing-like-this"}, nil
	})
	code, _, _ := connectWith("__pick", "nothing-like-this")
	if code != ExitOK || len(got.Matches) != 0 {
		t.Fatalf("code %d, %d matches", code, len(got.Matches))
	}
}

// Enter on a Host cannot connect: the shell captures stdout, and ssh needs it.
// The line to run goes to the prompt instead.
func TestPickPrintsAConnectLineForAChosenHost(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionChoose, Host: m.Matches[0]}, nil
	})
	code, out, errs := connectWith("__pick", "web1")
	if code != ExitOK || out != "hh web1.example.com\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestPickCancelPrintsNothingAndExitsOne(t *testing.T) {
	pickerEnv(t, cancelPicker)
	code, out, _ := connectWith("__pick", "web1")
	if code != ExitError || out != "" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
}

// --prompt seeds from the line being edited and gives the whole line back, so
// the pipe and flags after the Terms survive.
func TestPickPromptKeepsWhatFollowsTheTerms(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionSearchCommand, Query: "env:prod web1"}, nil
	})
	code, out, _ := connectWith("__pick", "--prompt", "hh search web1 --long | wc -l")
	if code != ExitOK || out != "hh search env:prod web1 --long | wc -l\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
	if got.Query != "web1" {
		t.Errorf("Query = %q, want web1", got.Query)
	}
}

// A prompt that is not an `hh search` line opens an empty Picker, and the
// result replaces the line.
func TestPickPromptOfSomethingElseSeedsNothing(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionSearchCommand, Query: "web1"}, nil
	})
	code, out, _ := connectWith("__pick", "--prompt", "ls -l")
	if code != ExitOK || out != "hh search web1\n" || got.Query != "" {
		t.Fatalf("code %d, stdout %q, Query %q", code, out, got.Query)
	}
}

func TestPickNeedsATerminal(t *testing.T) {
	pickerEnv(t, cancelPicker)
	isTTY = func() bool { return false }
	code, out, errs := connectWith("__pick")
	if code != ExitError || out != "" || errs == "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}
