package search

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// A Built-in key is one entry in builtinKeys: adding an entry is all it takes
// for a Filter term to keep Hosts by it.
func TestBuiltinKeyAddedToTheTableMatches(t *testing.T) {
	saved := builtinKeys
	t.Cleanup(func() { builtinKeys = saved })
	builtinKeys = append(slices.Clone(builtinKeys), builtinKey{
		name:        "initial",
		aliases:     []string{"first"},
		enumerated:  true,
		highlightIn: NameField,
		values: func(h model.Host) []string {
			return []string{string([]rune(h.Name)[:1])}
		},
	})
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"initial:w", []string{"web", "web1"}},
		{"first:W", []string{"web", "web1"}}, // alias, folded
		{"initial:we", []string{}},           // longer than the value: no substring
		{"initial:c", []string{"counter1.example.com"}},
	} {
		got := sorted(names(Run(filterHosts(), Parse(tt.query))))
		if !reflect.DeepEqual(got, tt.want) && (len(got) != 0 || len(tt.want) != 0) {
			t.Errorf("Run(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

// A Built-in key that keeps Hosts highlights too: the same table entry drives
// both, so a key cannot match a Host and mark nothing.
func TestBuiltinKeyAddedToTheTableHighlights(t *testing.T) {
	saved := builtinKeys
	t.Cleanup(func() { builtinKeys = saved })
	builtinKeys = append(slices.Clone(builtinKeys), builtinKey{
		name:        "region",
		aliases:     []string{"rgn"},
		highlightIn: AddrField,
		values:      func(h model.Host) []string { return nil },
	})
	for _, q := range []string{"region:east", "rgn:east"} {
		if got := marked("us-east-1", Parse(q).Highlight("us-east-1", AddrField)); got != "us-EAST-1" {
			t.Errorf("Highlight(%q) = %q, want us-EAST-1", q, got)
		}
		if got := marked("us-east-1", Parse(q).Highlight("us-east-1", NameField)); got != "us-east-1" {
			t.Errorf("Highlight(%q) on a name = %q, want nothing marked", q, got)
		}
	}
}
