package search

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// "*" is never offered as a Choice, it only matters when typed. A negated key
// has no Choices, since "!key:" alone constrains nothing; "!key:" and a value
// still completes.
func TestANegatedKeyHasNoChoicesAndNothingOffersStar(t *testing.T) {
	hosts := []model.Host{
		{Name: "a", Sources: []model.Provenance{src("s", "inventory", map[string]string{"env": "prod", "region": "east"})}},
		{Name: "b", Sources: []model.Provenance{src("s", "inventory", map[string]string{"env": "dev"})}},
	}
	v := NewVocabulary(hosts)
	for _, term := range []string{"!", "!e", "!env", "!name", "!source"} {
		if got := terms(v.Complete(term)); len(got) != 0 {
			t.Errorf("Complete(%q) = %v, want nothing", term, got)
		}
		if got := terms(v.CompleteWithin(term, []int{0, 1})); len(got) != 0 {
			t.Errorf("CompleteWithin(%q) = %v, want nothing", term, got)
		}
	}
	for _, term := range []string{"", "e", "env", "!env:", "env:", "!source:"} {
		for _, c := range v.Complete(term) {
			if c.Term == "!env:*" || c.Term[len(c.Term)-1] == '*' {
				t.Errorf("Complete(%q) offers %q", term, c.Term)
			}
		}
	}
	if got := terms(v.Complete("!env:")); len(got) != 2 {
		t.Errorf("!env: offers %v, want its two values", got)
	}
}
