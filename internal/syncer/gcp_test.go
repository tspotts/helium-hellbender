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
				if err := c.SetEnumeratedAt("gcp", tt.at, discoveryHash(src)); err != nil {
					t.Fatal(err)
				}
			}
			known, skip, err := skipEnumeration(NewFreshness(withSource(cfg, tt.src), nil, now), c, tt.src, tt.scopes, now)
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
	if err := c.SetEnumeratedAt("gcp", now.Add(-5*time.Minute), discoveryHash(src)); err != nil {
		t.Fatal(err)
	}
	if _, skip, _ := skipEnumeration(NewFreshness(withSource(cfg, src), nil, now), c, src, nil, now); skip {
		t.Error("skipped although older than the Source's stale_after")
	}
}

func TestSkipEnumerationTiesTheSkipToTheDiscoveryConfig(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	base := config.Source{Name: "gcp", Type: "gcp", Folders: []string{"100", "200"}, Include: []string{"a-*", "b-*"}}
	cfg := &config.Config{Settings: config.Settings{StaleAfter: config.Duration{Duration: time.Hour}}}
	with := func(f func(*config.Source)) config.Source {
		s := base
		f(&s)
		return s
	}
	tests := []struct {
		name     string
		stored   *string // nil: timestamp but no hash
		src      config.Source
		wantSkip bool
	}{
		{"unchanged skips", ptr(discoveryHash(base)), base, true},
		{"no stored hash enumerates", nil, base, false},
		{"added folder enumerates", ptr(discoveryHash(base)), with(func(s *config.Source) { s.Folders = []string{"100", "200", "300"} }), false},
		{"added organization enumerates", ptr(discoveryHash(base)), with(func(s *config.Source) { s.Organizations = []string{"9"} }), false},
		{"widened include enumerates", ptr(discoveryHash(base)), with(func(s *config.Source) { s.Include = []string{"a-*", "b-*", "c-*"} }), false},
		{"added exclude enumerates", ptr(discoveryHash(base)), with(func(s *config.Source) { s.Exclude = []string{"x-*"} }), false},
		{"reordered lists skip", ptr(discoveryHash(base)), with(func(s *config.Source) { s.Folders = []string{"200", "100"}; s.Include = []string{"b-*", "a-*"} }), true},
		{"edited projects alone skips", ptr(discoveryHash(base)), with(func(s *config.Source) { s.Projects = []string{"extra"} }), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := cache.Open(filepath.Join(t.TempDir(), "cache.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if tt.stored != nil {
				if err := c.SetEnumeratedAt("gcp", now.Add(-time.Minute), *tt.stored); err != nil {
					t.Fatal(err)
				}
			} else if err := c.SetEnumeratedAt("gcp", now.Add(-time.Minute), ""); err != nil {
				t.Fatal(err)
			}
			if _, skip, err := skipEnumeration(NewFreshness(withSource(cfg, tt.src), nil, now), c, tt.src, nil, now); err != nil || skip != tt.wantSkip {
				t.Errorf("skip = %v, %v; want %v", skip, err, tt.wantSkip)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// withSource is cfg with src configured, so thresholds resolve for it.
func withSource(cfg *config.Config, src config.Source) *config.Config {
	c := *cfg
	c.Sources = []config.Source{src}
	return &c
}
