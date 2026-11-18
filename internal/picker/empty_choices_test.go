package picker

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

func envRegionHost(name, env, region string) model.Host {
	return model.Host{Name: name, Sources: []model.Provenance{{
		Source: "inv", SourceType: "inventory", Scope: "s",
		Rows: modeltest.AttrRows(map[string]model.Values{"env": {env}, "region": {region}})}}}
}

// narrowing has three prod Hosts (two in a, one in b) and a dev Host in c.
func narrowing() []model.Host {
	return []model.Host{
		envRegionHost("h1", "prod", "a"), envRegionHost("h2", "prod", "a"),
		envRegionHost("h3", "prod", "b"), envRegionHost("h4", "dev", "c"),
	}
}

// completingWithin is completing, where Choices count the Hosts the rest of the Query keeps.
func completingWithin(hs []model.Host, query string, e settings.EmptyChoices) Model {
	v := search.NewVocabulary(hs)
	m := New(func(q string) []model.Host { return search.Run(hs, search.Parse(q)) }, query)
	m.SetComplete(v.CompleteIn)
	m.Options.EmptyChoices = e
	return m
}

func counted(m Model) []search.Completion { return m.complete.cands }

func TestChoicesCountOnlyHostsTheRestOfTheQueryKeeps(t *testing.T) {
	m := press(completingWithin(narrowing(), "env:prod region:", settings.EmptyChoicesKeep), KeyTab)
	want := []search.Completion{{Term: "region:a$", Hosts: 2}, {Term: "region:b$", Hosts: 1}, {Term: "region:c$", Hosts: 0}}
	if got := counted(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestTheTermBeingCompletedIsLeftOutOfTheRestEvenInTheMiddle(t *testing.T) {
	var rests []string
	m := New(func(q string) []model.Host { return nil }, "region: env:prod")
	m.SetComplete(func(term, rest string) []search.Completion {
		rests = append(rests, term+"|"+rest)
		return []search.Completion{{Term: "region:a", Hosts: 1}}
	})
	press(m, KeyHome, KeyRight, KeyRight, KeyRight, KeyRight, KeyRight, KeyRight, KeyRight, KeyTab) // Caret just after "region:"
	if got := rests[len(rests)-1]; got != "region:| env:prod" {
		t.Fatalf("term|rest = %q", got)
	}
}

func TestEmptyChoicesDimAreLastInFaintStyleAndCanBeAccepted(t *testing.T) {
	m := press(completingWithin(narrowing(), "env:prod region:", settings.EmptyChoicesDim), KeyTab)
	if got := choices(m); !reflect.DeepEqual(got, []string{"region:a$", "region:b$", "region:c$"}) {
		t.Fatalf("choices %v", got)
	}
	if view := m.View(80, 24); !strings.Contains(view, dimStyle.Render("c$")) {
		t.Fatalf("empty Choice is not faint:\n%q", view)
	}
	m = press(m, KeyShiftTab) // wraps to the last Choice
	if ls := boxLines(m, 80, 24); !strings.Contains(strings.Join(ls, "\n"), "0 hosts") {
		t.Fatalf("footer does not say 0 hosts:\n%s", strings.Join(ls, "\n"))
	}
	if len(m.Matches) != 0 {
		t.Fatalf("Choice preview of an empty Choice has %d Hosts", len(m.Matches))
	}
	m = press(m, KeyEnter)
	if m.Query != "env:prod region:c$ " {
		t.Fatalf("query %q", m.Query)
	}
}

func TestEmptyChoicesDimComeAfterNonEmptyOnesEvenAcrossPrefixAndContains(t *testing.T) {
	hs := []model.Host{envRegionHost("h1", "prod", "xa"), envRegionHost("h2", "dev", "ab")}
	m := press(completingWithin(hs, "env:prod region:a", settings.EmptyChoicesDim), KeyTab)
	if got := choices(m); !reflect.DeepEqual(got, []string{"region:xa$", "region:ab$"}) {
		t.Fatalf("choices %v", got)
	}
}

func TestEmptyChoicesHideLeavesThemOutAndNoneLeftMeansNoBox(t *testing.T) {
	m := press(completingWithin(narrowing(), "env:prod region:", settings.EmptyChoicesHide), KeyTab)
	if got := choices(m); !reflect.DeepEqual(got, []string{"region:a$", "region:b$"}) {
		t.Fatalf("choices %v", got)
	}
	m = press(completingWithin(narrowing(), "env:dev region:a", settings.EmptyChoicesHide), KeyTab)
	if m.complete.open {
		t.Fatalf("box opened with only empty Choices: %v", choices(m))
	}
}

// A negated key Choice keeps the Hosts that lack the key, so it is empty when
// every kept Host has it.
func TestANegatedKeyChoiceIsEmptyWhenEveryKeptHostHasTheKey(t *testing.T) {
	m := press(completingWithin(narrowing(), "env:prod !", settings.EmptyChoicesDim), KeyTab)
	if got := choices(m); !reflect.DeepEqual(got, []string{"!env:*", "!name:*", "!region:*", "!source:*"}) {
		t.Fatalf("choices %v", got)
	}
	for _, c := range counted(m) {
		if c.Hosts != 0 {
			t.Errorf("%s counts %d, want 0", c.Term, c.Hosts)
		}
	}
	m = press(completingWithin(narrowing(), "env:prod !", settings.EmptyChoicesHide), KeyTab)
	if m.complete.open {
		t.Fatalf("box opened with only an empty Choice: %v", choices(m))
	}
}

func TestEmptyChoicesKeepShowsThemLikeAnyOther(t *testing.T) {
	m := press(completingWithin(narrowing(), "env:prod region:", settings.EmptyChoicesKeep), KeyTab)
	if view := m.View(80, 24); strings.Contains(view, dimStyle.Render("c")) {
		t.Fatalf("empty Choice is faint under keep:\n%q", view)
	}
	if got := choices(m); !reflect.DeepEqual(got, []string{"region:a$", "region:b$", "region:c$"}) {
		t.Fatalf("choices %v", got)
	}
}

func TestMidQueryTermCountsTheHostsTheTermsAfterItKeep(t *testing.T) {
	m := press(completingWithin(narrowing(), "region: env:prod", settings.EmptyChoicesKeep),
		KeyHome, KeyRight, KeyRight, KeyRight, KeyRight, KeyRight, KeyRight, KeyRight, KeyTab)
	want := []search.Completion{{Term: "region:a$", Hosts: 2}, {Term: "region:b$", Hosts: 1}, {Term: "region:c$", Hosts: 0}}
	if got := counted(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestBuiltInSourceValuesAndKeysCountKeptHosts(t *testing.T) {
	prod := envRegionHost("h1", "prod", "a")
	dev := envRegionHost("h2", "dev", "a")
	dev.Sources = []model.Provenance{{Source: "gcp1", SourceType: "gcp", Scope: "s",
		Rows: modeltest.AttrRows(map[string]model.Values{"env": {"dev"}, "region": {"a"}, "rack": {"r1"}})}}
	hs := []model.Host{prod, dev}
	m := press(completingWithin(hs, "env:prod source:", settings.EmptyChoicesKeep), KeyTab)
	want := []search.Completion{{Term: "source:inv$", Hosts: 1}, {Term: "source:inventory$", Hosts: 1},
		{Term: "source:gcp$", Hosts: 0}, {Term: "source:gcp1$", Hosts: 0}}
	if got := counted(m); !reflect.DeepEqual(got, want) {
		t.Errorf("source values: got %+v, want %+v", got, want)
	}
	m = press(completingWithin(hs, "env:prod r", settings.EmptyChoicesKeep), KeyTab)
	want = []search.Completion{{Term: "region:", Hosts: 1}, {Term: "rack:", Hosts: 0}}
	if got := counted(m); !reflect.DeepEqual(got, want) {
		t.Errorf("keys: got %+v, want %+v", got, want)
	}
}

// Without a completion function there is no Completion box, so the mode has no
// visible effect.
func TestEmptyChoicesModeHasNoEffectWithoutACompletionFunction(t *testing.T) {
	base := press(New(func(q string) []model.Host { return nil }, "env:prod region:"), KeyTab).View(80, 24)
	for _, e := range []settings.EmptyChoices{settings.EmptyChoicesDim, settings.EmptyChoicesHide, settings.EmptyChoicesKeep} {
		m := New(func(q string) []model.Host { return nil }, "env:prod region:")
		m.Options.EmptyChoices = e
		if got := press(m, KeyTab).View(80, 24); got != base {
			t.Errorf("%v changes the view without a completion function", e)
		}
	}
}
