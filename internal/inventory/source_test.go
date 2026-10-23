package inventory

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

	got := Fetch("inv", []string{fresh, stale}, due)

	if len(got.Exists) != 2 || !got.Authoritative {
		t.Errorf("want both Scopes to exist in an authoritative set, got %+v", got)
	}
	if len(got.Results) != 1 || got.Results[0].Scope != stale || len(got.Results[0].Observations) != 1 {
		t.Errorf("only the stale Scope should be fetched: %+v", got.Results)
	}
}

// A host var named like the group Attribute does not erase the host's groups.
func TestAHostVarNamedGroupKeepsTheGroupsAndItsOwnValue(t *testing.T) {
	obs, _, err := Parse(strings.NewReader("[web]\nweb1 group=blue\n[edge]\nweb1\n"))
	if err != nil || len(obs) != 1 {
		t.Fatalf("%+v, %v", obs, err)
	}
	if got, want := obs[0].Attributes["group"], (model.Values{"blue", "edge", "web"}); !slices.Equal(got, want) {
		t.Errorf("group = %v, want %v", got, want)
	}
}
