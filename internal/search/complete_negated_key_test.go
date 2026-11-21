package search

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// "*" is never offered as a Choice, it only matters when typed. A negated key
// completes to "!key:" like a positive one, a stepping stone that reopens on
// the key's values, and counts the Hosts that lack the key.
func TestANegatedKeyCompletesToItsStepAndNothingOffersStar(t *testing.T) {
	hosts := []model.Host{
		{Name: "a", Sources: []model.Provenance{src("s", "inventory", map[string]string{"env": "prod", "region": "east"})}},
		{Name: "b", Sources: []model.Provenance{src("s", "inventory", map[string]string{"env": "dev"})}},
	}
	v := NewVocabulary(hosts)
	got := map[string]int{}
	for _, c := range v.Complete("!reg") {
		got[c.Term] = c.Hosts
	}
	if want := map[string]int{"!region:": 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("Complete(!reg) = %v, want %v", got, want)
	}
	for _, term := range []string{"!e", "!env"} {
		if got := terms(v.CompleteWithin(term, []int{0, 1})); !reflect.DeepEqual(got, []string{"!env:"}) {
			t.Errorf("CompleteWithin(%q) = %v, want [!env:]", term, got)
		}
	}
	if got := terms(v.Complete("!!e")); len(got) != 0 {
		t.Errorf("!!e offers %v", got)
	}
	for _, term := range []string{"", "!", "e", "env", "!env", "!env:", "env:", "!source:"} {
		for _, c := range v.Complete(term) {
			if strings.HasSuffix(c.Term, "*") {
				t.Errorf("Complete(%q) offers %q", term, c.Term)
			}
		}
	}
	if got := terms(v.Complete("!env:")); len(got) != 2 {
		t.Errorf("!env: offers %v, want its two values", got)
	}
}
