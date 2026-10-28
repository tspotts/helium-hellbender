package search

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

// agreementHosts is the one Host set every case below runs over. The values
// "prod" and "preprod" overlap on purpose: a Filter term for one must not
// keep, highlight or count the other.
func agreementHosts() []model.Host {
	return []model.Host{
		{
			Name: "g-prod", Addresses: []model.Address{{Kind: "internal", Value: "10.0.0.1"}},
			Sources: append(modeltest.LabelSources("env=prod", "tier=web"), []model.Provenance{{Source: "gcp", SourceType: "gcp",
				Rows: modeltest.AttrRows(map[string]model.Values{"stage": {"prod"}, "zone": {"us-east1-b"}})}}...),
		},
		{
			Name: "g-pre", Addresses: []model.Address{{Kind: "internal", Value: "10.0.0.2"}},
			Sources: append(modeltest.LabelSources("env=preprod"), []model.Provenance{{Source: "gcp", SourceType: "gcp",
				Rows: modeltest.AttrRows(map[string]model.Values{"stage": {"preprod"}})}}...),
		},
		{
			Name: "c-prod", Sources: append(modeltest.LabelSources("env=prod"), []model.Provenance{{Source: "chef", SourceType: "chef",
				Rows: modeltest.AttrRows(map[string]model.Values{"stage": {"prod"}})}}...),
		},
		{
			Name: "c-dev", Sources: append(modeltest.LabelSources("env=dev"), []model.Provenance{{Source: "chef", SourceType: "chef",
				Rows: modeltest.AttrRows(map[string]model.Values{"stage": {"dev"}})}}...),
		},
		{Name: "bare"},
	}
}

// keptNames are the names of the Hosts the Query keeps, sorted.
func keptNames(hosts []model.Host, q Query) []string {
	out := []string{}
	for _, i := range Kept(hosts, q) {
		out = append(out, hosts[i].Name)
	}
	slices.Sort(out)
	return out
}

// highlightedNames are the names of the Hosts with a marked character in a
// field the Picker draws (name, address, Source, label, Attribute value), sorted.
func highlightedNames(hosts []model.Host, q Query) []string {
	out := []string{}
	for _, h := range hosts {
		if hostHighlighted(h, q) {
			out = append(out, h.Name)
		}
	}
	slices.Sort(out)
	return out
}

func hostHighlighted(h model.Host, q Query) bool {
	marked := func(text string, f Field) bool { return slices.Contains(q.Highlight(text, f), true) }
	if marked(h.Name, NameField) {
		return true
	}
	for _, a := range h.Addresses {
		if marked(a.Value, AddrField) {
			return true
		}
	}
	for _, s := range h.Sources {
		if marked(s.Source, SourceField) {
			return true
		}
		for _, r := range s.Rows {
			for _, v := range r.Values {
				if marked(v, AttributeField(r.Label)) {
					return true
				}
			}
		}
	}
	return false
}

// A Filter term is one concept: the Hosts a Query keeps, the Hosts it
// Highlights and the Hosts a Choice counts are the same Hosts. Each case runs a
// Built-in key, an Attribute key and a Label key over one shared Host set.
func TestKeptHighlightAndChoicesAgreeOnEachFilterTerm(t *testing.T) {
	hosts := agreementHosts()
	v := NewVocabulary(hosts)
	for _, tt := range []struct {
		name  string
		term  string   // the Choice to complete, then run as a Query
		want  []string // the Hosts it keeps, as a literal
		rest  string   // the rest of the Query the Choice is counted in
		count int      // the Choice's Hosts, as a literal
	}{
		{"Built-in key", "source:gcp", []string{"g-pre", "g-prod"}, "", 2},
		{"Attribute key", "stage:prod", []string{"c-prod", "g-prod"}, "", 2},
		{"Label key", "env:prod", []string{"c-prod", "g-prod"}, "", 2},
		{"Label key, overlapping value", "env:preprod", []string{"g-pre"}, "", 1},
		{"Built-in key in the rest of a Query", "source:gcp", []string{"g-pre", "g-prod"}, "env:prod$", 1},
		{"Attribute key in the rest of a Query", "stage:prod", []string{"c-prod", "g-prod"}, "source:chef", 1},
		{"Label key in the rest of a Query", "env:dev", []string{"c-dev"}, "stage:dev", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// $ makes the term exact, as a Choice's value is a whole value.
			q := Parse(tt.term + "$")
			if got := keptNames(hosts, q); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("kept(%q) = %v, want %v", tt.term, got, tt.want)
			}
			if got := highlightedNames(hosts, q); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("highlighted(%q) = %v, kept %v", tt.term, got, tt.want)
			}
			key, sep, _, _ := SplitTerm(tt.term)
			var found *Completion
			choices := v.CompleteIn(key+sep, tt.rest)
			for i := range choices {
				if choices[i].Term == tt.term {
					found = &choices[i]
				}
			}
			if found == nil {
				t.Fatalf("CompleteIn(%q, %q) has no Choice %q: %v", key+sep, tt.rest, tt.term, choices)
			}
			// A Choice counts the Hosts the rest of the Query keeps that also
			// hold the term: the Hosts the whole Query keeps.
			whole := keptNames(hosts, Parse(tt.rest+" "+tt.term+"$"))
			if found.Hosts != len(whole) || found.Hosts != tt.count {
				t.Errorf("Choice %q counts %d Hosts; whole Query keeps %v; want %d", tt.term, found.Hosts, whole, tt.count)
			}
		})
	}
}

// The agreement also holds for a Filter term that is not exact: the Hosts kept
// are the Hosts Highlighted, whatever the substring.
func TestKeptAndHighlightAgreeOnSubstringFilterTerms(t *testing.T) {
	hosts := agreementHosts()
	for _, qs := range []string{"env:prod", "stage:pre", "name:prod", "addr:10.0.0.1", "source:chef", "tier:we"} {
		q := Parse(qs)
		kept, marked := keptNames(hosts, q), highlightedNames(hosts, q)
		if len(kept) == 0 {
			t.Errorf("%q keeps nothing, so it proves nothing", qs)
		}
		if !reflect.DeepEqual(kept, marked) {
			t.Errorf("%q keeps %v but highlights %v", qs, kept, marked)
		}
	}
}
