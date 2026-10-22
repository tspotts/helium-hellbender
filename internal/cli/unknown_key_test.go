package cli

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// The Picker hint words an unknown key the way search does, which is also the
// wording of the stderr line.
func TestUnknownKeyHintUsesTheSearchMessage(t *testing.T) {
	hosts := []model.Host{{Name: "a", Labels: []string{"chef-policy=x"}}}
	hint := unknownKeyHinter(hosts)
	if got, want := hint("chef-polcy:x"), `unknown filter key "chef-polcy" (did you mean "chef-policy"?)`; got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
	if got, want := hint("zz:1"), `unknown filter key "zz"`; got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
	if got := hint("name:a"); got != "" {
		t.Errorf("hint for a known key = %q, want none", got)
	}
}
