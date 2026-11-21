package cli

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
	"github.com/tspotts/helium-hellbender/internal/picker"
)

// The Picker hint words an unknown key the way search does, which is also the
// wording of the stderr line.
func TestQueryHintUsesTheSearchMessageForAnUnknownKey(t *testing.T) {
	hosts := []model.Host{{Name: "a", Sources: modeltest.LabelSources("chef-policy=x")}}
	hint := queryHinter(hosts)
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

// A double negation is hinted too, before any unknown key.
func TestQueryHintReportsADoubleNegation(t *testing.T) {
	hosts := []model.Host{{Name: "a", Sources: modeltest.LabelSources("chef-policy=x")}}
	hint := queryHinter(hosts)
	if got, want := hint("zz:1 !!web"), `double negation "!!web": use a single "!"`; got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
	if got, want := hint("!!chef-policy:x"), `double negation "!!chef-policy:x": use a single "!"`; got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

// "same wording in hint and on stderr": for one Query, the Picker's Query line
// hint is the stderr warning of `hh search` without its "hh: " prefix.
func TestPickerHintIsTheSearchStderrMessageWithoutThePrefix(t *testing.T) {
	const query = "ansible_usr:deploy"
	var got picker.Model
	pickerEnvInv(t, "web1 ansible_user=deploy\napp2 ansible_user=deploy\n", func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	_, _, errs := connectWith("search", query)
	warning := strings.SplitN(errs, "\n", 2)[0]
	want := strings.TrimPrefix(warning, "hh: ")
	if want == warning {
		t.Fatalf("stderr line %q has no \"hh: \" prefix", warning)
	}

	connectWith() // bare hh opens the (stubbed) Picker over every Host
	for _, r := range query {
		got, _ = got.Update(picker.Key{Kind: picker.KeyRune, Rune: r})
	}
	line := ansi.Strip(strings.Split(got.View(200, 20), "\n")[0])
	if !strings.Contains(line, want) {
		t.Errorf("Query line %q lacks the stderr message %q", line, want)
	}
}
