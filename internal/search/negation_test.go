package search

import (
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

// Over fixedHosts: web1 has environment=live (inventory) and chef.environment=prod
// and a zone; db1 has environment=prod and group=db; 10.1.2.3 has no rows.
func TestNegatedAndAnyValueTerms(t *testing.T) {
	tests := []struct {
		query string
		want  []string
	}{
		// a negated Filter term drops a Host when any row of any tile matches
		{"!environment:prod", []string{"10.1.2.3"}}, // web1 has a prod row on its chef tile
		{"!environment:live", []string{"10.1.2.3", "db1"}},
		{"!environment:pro", []string{"10.1.2.3"}}, // substring, like a positive term
		{"!environment:pro$", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"!environment:prod$", []string{"10.1.2.3"}},
		{"!source:gcp-p1", []string{"10.1.2.3", "db1"}}, // a missing Source
		{"!source:inventory", []string{}},
		{"!name:web1", []string{"10.1.2.3", "db1"}},
		// a negated Free term is a plain substring
		{"!web", []string{"10.1.2.3", "db1"}},
		{"!wb1", []string{"10.1.2.3", "db1", "web1.corp.example.com"}}, // no subsequence match
		{"!web1 db", []string{"db1"}},
		// "*" is any value: the Host has a row for the key
		{"environment:*", []string{"db1", "web1.corp.example.com"}},
		{"environment:*$", []string{}}, // the exact value "*", which no Host has
		{"chef.environment:*", []string{"web1.corp.example.com"}},
		{"addr:*", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"name:*", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"source:*", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		// null is negation of any value
		{"!environment:*", []string{"10.1.2.3"}},
		{"!zone:*", []string{"10.1.2.3", "db1"}},
		{"!zone:* group:db", []string{"db1"}},
		{"!addr:*", []string{}},
		{"environment:* !zone:*", []string{"db1"}},
		// "*" only means any value as the whole value
		{"environment:pro*", []string{}},
		// a negation with nothing after it yet constrains nothing
		{"!", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"!environment:", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"!environment: web", []string{"web1.corp.example.com"}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got := names(Run(fixedHosts(), Parse(tt.query)))
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(sorted(got), tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// A Host is in exactly one of a Term and its negation.
func TestNegationIsTheComplement(t *testing.T) {
	hosts := fixedHosts()
	for _, term := range []string{"environment:prod", "environment:prod$", "environment:*", "source:gcp-p1", "web", "zone:us"} {
		pos := Kept(hosts, Parse(term))
		neg := Kept(hosts, Parse("!"+term))
		if len(pos)+len(neg) != len(hosts) {
			t.Errorf("%q keeps %v and !%[1]q keeps %v: want every Host exactly once", term, pos, neg)
		}
		for _, p := range pos {
			for _, n := range neg {
				if p == n {
					t.Errorf("Host %d is kept by both %q and its negation", p, term)
				}
			}
		}
	}
}

func TestNegatedTermsHighlightNothing(t *testing.T) {
	q := Parse("!environment:prod !web1")
	for _, text := range []string{"prod", "web1.corp.example.com"} {
		for _, f := range []Field{AttributeField("environment"), NameField} {
			for i, m := range q.Highlight(text, f) {
				if m {
					t.Errorf("Highlight(%q) marked rune %d for a negated term", text, i)
				}
			}
		}
	}
}

// An any-value term marks the whole of every value of a row its key applies
// to, and nothing in other fields.
func TestAnyValueTermHighlightsWholeValue(t *testing.T) {
	q := Parse("environment:*")
	for i, m := range q.Highlight("prod", AttributeField("environment")) {
		if !m {
			t.Errorf("Highlight(environment) left rune %d unmarked", i)
		}
	}
	for i, m := range q.Highlight("prod", AttributeField("zone")) {
		if m {
			t.Errorf("Highlight(zone) marked rune %d for an environment term", i)
		}
	}
	for i, m := range q.Highlight("web1.corp.example.com", NameField) {
		if m {
			t.Errorf("Highlight(name) marked rune %d for an environment term", i)
		}
	}
	// each value of a row is marked whole, the ", " between them is not
	want := []bool{true, true, true, true, false, false, true, true}
	got := q.Highlight("prod, qa", RowField("environment", []string{"prod", "qa"}))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Highlight(prod, qa) = %v, want %v", got, want)
	}
	fields := map[string]Field{"name": NameField, "addr": AddrField, "source": SourceField}
	for key, f := range fields {
		for i, m := range Parse(key+":*").Highlight("abc", f) {
			if !m {
				t.Errorf("%s:* left rune %d unmarked", key, i)
			}
		}
	}
}

// An empty value is not a value: a Host whose only values for a key are empty
// has no such row, for a row key and a Built-in key alike.
func TestAnyValueTermIgnoresEmptyValues(t *testing.T) {
	// the empty Host's Source has no name or type, so it has no source value
	// either; its name and address are empty for the same reason
	hosts := []model.Host{
		{Name: "empty", Aliases: []string{""}, Addresses: []model.Address{{Value: ""}},
			Sources: []model.Provenance{{
				Rows: modeltest.AttrRows(map[string]model.Values{"env": {""}})}}},
		{Name: "mixed", Sources: []model.Provenance{{Source: "inv", SourceType: "inv",
			Rows: modeltest.AttrRows(map[string]model.Values{"env": {"", "prod"}})}}},
		{Name: "none"},
	}
	tests := []struct {
		query string
		want  []string
	}{
		{"env:*", []string{"mixed"}},
		{"!env:*", []string{"empty", "none"}},
		{"source:*", []string{"mixed"}},
		{"!source:*", []string{"empty", "none"}},
		{"addr:*", []string{}},
		{"ip:*", []string{}},
		{"!addr:*", []string{"empty", "mixed", "none"}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got := sorted(names(Run(hosts, Parse(tt.query))))
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
	// Highlight marks nothing for an empty value, for a row key and Built-in keys
	for key, f := range map[string]Field{"env": AttributeField("env"), "name": NameField, "addr": AddrField, "source": SourceField} {
		if got := Parse(key+":*").Highlight("", f); len(got) != 0 {
			t.Errorf("%s:* Highlight of an empty value = %v, want nothing", key, got)
		}
	}
	// a row of several values marks each non-empty one whole, and the empty one nothing
	want := []bool{false, false, true, true, true, true}
	got := Parse("env:*").Highlight(", prod", RowField("env", []string{"", "prod"}))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Highlight(, prod) = %v, want %v", got, want)
	}
}

// Only a value of exactly "*" is any-value: with a trailing $ it is the exact
// value "*", so a literal "*" can be searched for.
func TestStarDollarIsTheLiteralStarValue(t *testing.T) {
	envHost := func(name, env string) model.Host {
		return model.Host{Name: name, Sources: []model.Provenance{{Source: "inv", SourceType: "inv",
			Rows: modeltest.AttrRows(map[string]model.Values{"env": {env}})}}}
	}
	hosts := []model.Host{
		envHost("star", "*"),
		envHost("prod", "prod"),
		envHost("empty", ""),
		{Name: "none"},
		// a Built-in key follows the same rule: the Host named "*" has it, "web" does not
		{Name: "*", Addresses: []model.Address{{Value: "*"}}},
		{Name: "web", Addresses: []model.Address{{Value: "10.0.0.1"}}},
	}
	tests := []struct {
		query string
		want  []string
	}{
		{"env:*$", []string{"star"}},
		{"!env:*$", []string{"*", "empty", "none", "prod", "web"}},
		{"env:*", []string{"prod", "star"}},
		{"!env:*", []string{"*", "empty", "none", "web"}},
		{"name:*$", []string{"*"}},
		{"addr:*$", []string{"*"}},
		{"name:* addr:*$", []string{"*"}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			if got := sorted(names(Run(hosts, Parse(tt.query)))); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
	q := Parse("env:*$")
	if got := q.Highlight("*", AttributeField("env")); !reflect.DeepEqual(got, []bool{true}) {
		t.Errorf("Highlight(*) = %v, want the whole value marked", got)
	}
	if got := q.Highlight("prod", AttributeField("env")); !reflect.DeepEqual(got, []bool{false, false, false, false}) {
		t.Errorf("Highlight(prod) = %v, want nothing marked", got)
	}
}

// The picker counts a key the way the Query keeps Hosts: a Host with only an
// empty value for the key is not counted.
func TestCompletionIgnoresEmptyValues(t *testing.T) {
	hosts := []model.Host{
		{Name: "empty", Sources: []model.Provenance{{
			Rows: modeltest.AttrRows(map[string]model.Values{"env": {""}})}}},
		{Name: "mixed", Sources: []model.Provenance{{Source: "inv", SourceType: "inv",
			Rows: modeltest.AttrRows(map[string]model.Values{"env": {"", "prod"}})}}},
	}
	got := map[string]int{}
	for _, c := range NewVocabulary(hosts).Complete("en") {
		got[c.Term] = c.Hosts
	}
	if want := map[string]int{"env:": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// "!!x" is not a negation of a negation: it constrains nothing, like a bare
// "!", and is reported instead of being read as the key or text "!x".
func TestDoubleNegationConstrainsNothing(t *testing.T) {
	hosts := fixedHosts()
	for _, q := range []string{"!!web", "!!environment:prod", "!!", "!!!web"} {
		if got := Run(hosts, Parse(q)); len(got) != len(hosts) {
			t.Errorf("Run(%q) kept %d of %d Hosts", q, len(got), len(hosts))
		}
		if got := UnknownKeys(hosts, Parse(q)); len(got) != 0 {
			t.Errorf("UnknownKeys(%q) = %+v, want none", q, got)
		}
	}
}

// Completing "!!env" must not offer "!!environment:*", the very term Parse
// ignores and reports.
func TestCompletionOffersNothingForADoubleNegation(t *testing.T) {
	v := NewVocabulary(fixedHosts())
	for _, term := range []string{"!!", "!!env", "!!environment:", "!!environment:pr"} {
		if got := v.Complete(term); len(got) != 0 {
			t.Errorf("Complete(%q) = %+v, want none", term, got)
		}
		if got := v.CompleteIn(term, "zone:*"); len(got) != 0 {
			t.Errorf("CompleteIn(%q) = %+v, want none", term, got)
		}
	}
}

func TestDoubleNegationsListsEachTermOnceInQueryOrder(t *testing.T) {
	var got []string
	for _, d := range Parse("a !!web b !!environment:prod !!web !ok").DoubleNegations() {
		got = append(got, d.Message())
	}
	want := []string{
		`double negation "!!web": use a single "!"`,
		`double negation "!!environment:prod": use a single "!"`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestUnknownKeysCoversNegatedTerms(t *testing.T) {
	got := UnknownKeys(fixedHosts(), Parse("!polcy:x !environment:prod"))
	if len(got) != 1 || got[0].Key != "polcy" {
		t.Fatalf("got %+v, want only the key polcy", got)
	}
}

// A negated Choice keeps the "!" and counts the Hosts it keeps, not the ones
// its positive Term has.
func TestCompletionOfANegatedTerm(t *testing.T) {
	hosts := fixedHosts()
	v := NewVocabulary(hosts)
	for _, rest := range []string{"", "zone:*", "!zone:*"} {
		for _, term := range []string{"!environment:", "!environment:pr", "!group:"} {
			cs := v.CompleteIn(term, rest)
			if len(cs) == 0 {
				t.Fatalf("CompleteIn(%q, %q) offered nothing", term, rest)
			}
			for _, c := range cs {
				if c.Term[0] != '!' {
					t.Errorf("CompleteIn(%q, %q): Choice %q lost the !", term, rest, c.Term)
				}
				if want := len(Kept(hosts, Parse(rest+" "+c.Term))); c.Hosts != want {
					t.Errorf("CompleteIn(%q, %q): Choice %q counts %d, but the Query keeps %d", term, rest, c.Term, c.Hosts, want)
				}
			}
		}
	}
}

// Completing a key offers "!key:*" counting the Hosts that lack the key.
func TestCompletionOfANegatedKeyCountsHostsWithoutIt(t *testing.T) {
	v := NewVocabulary(fixedHosts())
	got := map[string]int{}
	for _, c := range v.Complete("!zon") {
		got[c.Term] = c.Hosts
	}
	if want := map[string]int{"!zone:*": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A negated key Choice keeps exactly the Hosts it counts: its Term must
// constrain, so "!key:" alone (which keeps every Host) is not offered.
func TestANegatedKeyChoiceKeepsExactlyTheHostsItCounts(t *testing.T) {
	hosts := fixedHosts()
	v := NewVocabulary(hosts)
	for _, rest := range []string{"", "zone:*", "!zone:*"} {
		for _, term := range []string{"!", "!z", "!e"} {
			cs := v.CompleteIn(term, rest)
			if len(cs) == 0 {
				t.Fatalf("CompleteIn(%q, %q) offered nothing", term, rest)
			}
			for _, c := range cs {
				if want := len(Kept(hosts, Parse(rest+" "+c.Term))); c.Hosts != want {
					t.Errorf("CompleteIn(%q, %q): Choice %q counts %d, but the Query keeps %d", term, rest, c.Term, c.Hosts, want)
				}
			}
		}
	}
}
