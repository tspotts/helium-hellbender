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
		name:       "initial",
		aliases:    []string{"first"},
		enumerated: true,
		field:      NameField,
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
		{"initial:we", []string{}},           // enumerated: whole value only
		{"initial:c", []string{"counter1.example.com"}},
	} {
		got := sorted(names(Run(filterHosts(), Parse(tt.query))))
		if !reflect.DeepEqual(got, tt.want) && !(len(got) == 0 && len(tt.want) == 0) {
			t.Errorf("Run(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}
