package gcp_test

import (
	"context"
	"sort"
	"sync"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestFetchReportsPlannedThenEachFinishedScope(t *testing.T) {
	f := newFake(t)
	emptyProjects(f, "a", "b", "c")
	var mu sync.Mutex
	var got []model.Progress
	gcp.Fetch(context.Background(), "gcp", gcp.Options{
		Projects: []string{"a", "b", "c"},
		Due:      func(s string) bool { return s != "c" },
		Progress: func(p model.Progress) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, p)
		},
	}, f.client())

	if len(got) == 0 || got[0].Planned != 2 || got[0].Source != "gcp" {
		t.Fatalf("first event must plan the 2 Due Scopes, got %+v", got)
	}
	var done []string
	for _, p := range got[1:] {
		if p.Source != "gcp" || p.Planned != 0 {
			t.Errorf("unexpected event %+v", p)
		}
		done = append(done, p.Scope.Scope)
	}
	sort.Strings(done)
	if len(done) != 2 || done[0] != "a" || done[1] != "b" {
		t.Errorf("finished Scopes = %v, want [a b]", done)
	}
}
