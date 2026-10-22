package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// unknownKeyHint is the hint func the CLI installs, over the test Hosts.
func unknownKeyHint(q string) string {
	for _, u := range search.UnknownKeys(hosts, search.Parse(q)) {
		return "unknown key " + u.Key
	}
	return ""
}

func queryLine(m Model, width int) string {
	return ansi.Strip(strings.Split(m.View(width, 20), "\n")[0])
}

func TestQueryLineHintsAnUnknownFilterKeyOnlyOnceTheTermHasAValue(t *testing.T) {
	m := New(engine, "")
	m.SetHint(unknownKeyHint)
	for _, step := range []struct {
		typed    string
		wantHint bool
	}{
		{"environmnt", false}, // a Free term so far: no separator
		{":", false},          // a separator and no value yet
		{"p", true},           // separator plus one character
		{"rod", true},
	} {
		m = typeString(m, step.typed)
		got := strings.Contains(queryLine(m, 80), "unknown key environmnt")
		if got != step.wantHint {
			t.Fatalf("after %q: hint shown = %v, want %v\nquery line: %q", m.Query, got, step.wantHint, queryLine(m, 80))
		}
	}
	// the hint goes when the key is fixed
	m = press(m, KeyDeleteToStart)
	m = typeString(m, "environment:prod")
	if strings.Contains(queryLine(m, 80), "unknown key") {
		t.Fatalf("known key still hinted: %q", queryLine(m, 80))
	}
}

func TestQueryLineDropsTheHintWhenItDoesNotFit(t *testing.T) {
	m := New(engine, "zzzzzzzz:x")
	m.SetHint(unknownKeyHint)
	if got := queryLine(m, 80); !strings.Contains(got, "unknown key zzzzzzzz") {
		t.Fatalf("wide: %q", got)
	}
	if got := queryLine(m, 24); strings.Contains(got, "unknown") || !strings.Contains(got, "zzzzzzzz:x") {
		t.Fatalf("narrow: %q", got)
	}
}

func TestNoHintFuncNoHint(t *testing.T) {
	if got := queryLine(New(engine, "zzzzzzzz:x"), 80); strings.Contains(got, "unknown") {
		t.Fatalf("got %q", got)
	}
}

// The hint reads the key through Parse, so "=" and ":" hint alike, and a later
// separator in the value does not change the key.
func TestQueryLineHintsTheSameKeyForEitherSeparator(t *testing.T) {
	for _, q := range []string{"environmnt:prod", "environmnt=prod", "environmnt=a:b", "environmnt:a=b"} {
		m := New(engine, q)
		m.SetHint(unknownKeyHint)
		if got := queryLine(m, 80); !strings.Contains(got, "unknown key environmnt") {
			t.Errorf("%q: query line %q", q, got)
		} else if strings.Contains(got, "unknown key environmnt=") || strings.Contains(got, "unknown key environmnt:") {
			t.Errorf("%q: key split past the first separator: %q", q, got)
		}
	}
}
