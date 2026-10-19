package inventory

import (
	"os"
	"path/filepath"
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

	got := Fetch("inv", []string{fresh, stale}, Options{Due: due})

	if len(got) != 2 {
		t.Fatalf("want both Scopes reported, got %+v", got)
	}
	if !got[0].Skipped || got[0].Status != model.StatusOK || got[0].Err != "" || len(got[0].Observations) != 0 {
		t.Errorf("fresh Scope should be skipped untouched: %+v", got[0])
	}
	if got[1].Skipped || len(got[1].Observations) != 1 {
		t.Errorf("stale Scope should be fetched: %+v", got[1])
	}
}
