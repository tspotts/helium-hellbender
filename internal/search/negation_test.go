package search

import (
	"reflect"
	"testing"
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
		{"environment:*$", []string{"db1", "web1.corp.example.com"}},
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

func TestUnknownKeysCoversNegatedTerms(t *testing.T) {
	got := UnknownKeys(fixedHosts(), Parse("!polcy:x !environment:prod"))
	if len(got) != 1 || got[0].Key != "polcy" {
		t.Fatalf("got %+v, want only the key polcy", got)
	}
}

func TestCompletionKeepsTheNegation(t *testing.T) {
	v := NewVocabulary(fixedHosts())
	for _, term := range []string{"environment:pr", "env"} {
		pos, neg := v.Complete(term), v.Complete("!"+term)
		if len(pos) == 0 || len(pos) != len(neg) {
			t.Fatalf("Complete(%q) = %v, Complete(!%[1]q) = %v: want the same Choices", term, pos, neg)
		}
		for i := range pos {
			if neg[i].Term != "!"+pos[i].Term || neg[i].Hosts != pos[i].Hosts {
				t.Errorf("Choice %d: got %+v, want %q with count %d", i, neg[i], "!"+pos[i].Term, pos[i].Hosts)
			}
		}
	}
}
