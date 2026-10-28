package inventory

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestFetchSkipsScopesThatAreNotDueWithoutReadingThem(t *testing.T) {
	dir := t.TempDir()
	fresh := filepath.Join(dir, "fresh.ini")
	stale := filepath.Join(dir, "stale.ini")
	if err := os.WriteFile(stale, []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// fresh.ini does not exist: reading it would fail the Scope.
	due := func(scope string) bool { return scope == stale }

	got := Fetch("inv", []string{fresh, stale}, due, exampleEngine(t))

	if len(got.Exists) != 2 || !got.Authoritative {
		t.Errorf("want both Scopes to exist in an authoritative set, got %+v", got)
	}
	if len(got.Results) != 1 || got.Results[0].Scope != stale || len(got.Results[0].Observations) != 1 {
		t.Errorf("only the stale Scope should be fetched: %+v", got.Results)
	}
}

// A host var named group does not erase the host's groups: the group row has
// the groups and the expanded variable rows have the var, under the same label.
func TestAHostVarNamedGroupKeepsTheGroupsAndItsOwnValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.ini")
	if err := os.WriteFile(path, []byte("[web]\nweb1 group=blue\n[edge]\nweb1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Fetch("inv", []string{path}, nil, exampleEngine(t))
	if len(got.Results) != 1 || len(got.Results[0].Observations) != 1 {
		t.Fatalf("results = %+v", got.Results)
	}
	want := []model.Row{
		{Label: "group", Values: model.Values{"edge", "web"}},
		{Label: "group", Values: model.Values{"blue"}},
	}
	if rows := got.Results[0].Observations[0].Rows; !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v, want %+v", rows, want)
	}
}

// A host line's port is the ansible_port variable unless the line sets one.
func TestAPortOnTheHostLineIsTheAnsiblePortVar(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.ini")
	if err := os.WriteFile(path, []byte("a.example.com:2222\nb.example.com:2222 ansible_port=22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Fetch("inv", []string{path}, nil, exampleEngine(t))
	var ports []string
	for _, o := range got.Results[0].Observations {
		for _, r := range o.Rows {
			if r.Label == "ansible_port" {
				ports = append(ports, o.Name+"="+r.Values.String())
			}
		}
	}
	if want := []string{"a.example.com=2222", "b.example.com=22"}; !slices.Equal(ports, want) {
		t.Errorf("ports = %v, want %v", ports, want)
	}
}

// exampleEngine is the Example config's inventory Templates.
func exampleEngine(t *testing.T) *engine.Engine {
	t.Helper()
	src, ok := config.ExampleSource("inventory")
	if !ok {
		t.Fatal("no inventory entry in the Example config")
	}
	e, err := engine.New(src.TemplateSpec())
	if err != nil {
		t.Fatal(err)
	}
	return e
}
