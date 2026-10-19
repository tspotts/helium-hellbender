package syncer

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestSkipEnumeration(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	src := config.Source{Name: "gcp", Type: "gcp", Folders: []string{"100"}}
	cfg := &config.Config{
		Settings: config.Settings{StaleAfter: config.Duration{Duration: time.Hour}},
		Sources:  []config.Source{src},
	}
	scope := func(name, status string) cache.ScopeStatus {
		return cache.ScopeStatus{Source: "gcp", Scope: name, Status: status}
	}
	ok := []cache.ScopeStatus{scope("folders/100", model.StatusFailed), scope("proj-a", model.StatusOK), scope("proj-b", model.StatusPartial)}

	tests := []struct {
		name     string
		at       time.Time // zero: never enumerated
		scopes   []cache.ScopeStatus
		src      config.Source
		wantSkip bool
		want     []string
	}{
		{"fresh skips; folder failure Scope is not a project", now.Add(-time.Minute), ok, src, true, []string{"proj-a", "proj-b"}},
		{"missing timestamp enumerates", time.Time{}, ok, src, false, nil},
		{"expired timestamp enumerates", now.Add(-2 * time.Hour), ok, src, false, nil},
		{"future timestamp enumerates", now.Add(time.Hour), ok, src, false, nil},
		{"failed project Scope enumerates", now.Add(-time.Minute), append([]cache.ScopeStatus{scope("proj-c", model.StatusFailed)}, ok...), src, false, nil},
		{"explicit projects only never skips", now.Add(-time.Minute), ok, config.Source{Name: "gcp", Type: "gcp", Projects: []string{"proj-a"}}, false, nil},
		{"other Source types never skip", now.Add(-time.Minute), ok, config.Source{Name: "gcp", Type: "chef"}, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := cache.Open(filepath.Join(t.TempDir(), "cache.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if !tt.at.IsZero() {
				if err := c.SetEnumeratedAt("gcp", tt.at); err != nil {
					t.Fatal(err)
				}
			}
			known, skip, err := skipEnumeration(cfg, c, tt.src, tt.scopes, now)
			if err != nil {
				t.Fatal(err)
			}
			if skip != tt.wantSkip || !reflect.DeepEqual(known, tt.want) {
				t.Errorf("skip = %v known = %v, want %v %v", skip, known, tt.wantSkip, tt.want)
			}
		})
	}
}

func TestSkipEnumerationHonoursThePerSourceThreshold(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	src := config.Source{Name: "gcp", Type: "gcp", Folders: []string{"100"}, StaleAfter: config.Duration{Duration: time.Minute, Set: true}}
	cfg := &config.Config{Settings: config.Settings{StaleAfter: config.Duration{Duration: time.Hour}}}
	c, err := cache.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetEnumeratedAt("gcp", now.Add(-5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, skip, _ := skipEnumeration(cfg, c, src, nil, now); skip {
		t.Error("skipped although older than the Source's stale_after")
	}
}
