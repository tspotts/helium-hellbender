package syncer

import (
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
	scope := func(name, status string) cache.ScopeStatus {
		return cache.ScopeStatus{Source: "gcp", Scope: name, Status: status}
	}
	ok := []cache.ScopeStatus{scope("folders/100", model.StatusFailed), scope("proj-a", model.StatusOK), scope("proj-b", model.StatusPartial)}

	tests := []struct {
		name       string
		at         time.Time // zero: never enumerated
		scopes     []cache.ScopeStatus
		src        config.Source
		background bool
		wantSkip   bool
		want       []string
	}{
		{"fresh skips; folder failure Scope is not a project", now.Add(-time.Minute), ok, src, true, true, []string{"proj-a", "proj-b"}},
		{"foreground Sync never skips", now.Add(-time.Minute), ok, src, false, false, nil},
		{"missing timestamp enumerates", time.Time{}, ok, src, true, false, nil},
		{"expired timestamp enumerates", now.Add(-2 * time.Hour), ok, src, true, false, nil},
		{"future timestamp enumerates", now.Add(time.Hour), ok, src, true, false, nil},
		{"failed project Scope enumerates", now.Add(-time.Minute), append([]cache.ScopeStatus{scope("proj-c", model.StatusFailed)}, ok...), src, true, false, nil},
		{"explicit projects only never skips", now.Add(-time.Minute), ok, config.Source{Name: "gcp", Type: "gcp", Projects: []string{"proj-a"}}, true, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := request{background: tt.background, now: now, staleAfter: time.Hour, cached: tt.scopes}
			if !tt.at.IsZero() {
				req.state = encodeEnumState(tt.at, discoveryHash(src))
			}
			known, skip := skipEnumeration(req, tt.src)
			if skip != tt.wantSkip || !reflect.DeepEqual(known, tt.want) {
				t.Errorf("skip = %v known = %v, want %v %v", skip, known, tt.wantSkip, tt.want)
			}
		})
	}
}

func TestSkipEnumerationHonoursThePerSourceThreshold(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	src := config.Source{Name: "gcp", Type: "gcp", Folders: []string{"100"}}
	req := request{background: true, now: now, staleAfter: time.Minute, state: encodeEnumState(now.Add(-5*time.Minute), discoveryHash(src))}
	if _, skip := skipEnumeration(req, src); skip {
		t.Error("skipped although older than the Source's stale_after")
	}
}

func TestEnumStateKeepsSubSecondPrecision(t *testing.T) {
	at := time.Unix(1_700_000_000, 900_000_000)
	got, _ := decodeEnumState(encodeEnumState(at, "h"))
	// Truncating to whole seconds would age the timestamp by up to a second.
	if !got.Equal(at) {
		t.Errorf("decoded %v, want %v", got, at)
	}
}

func TestUnreadableEnumStateMeansNeverEnumerated(t *testing.T) {
	for _, raw := range []string{"", "1", "not json", `{"enumerated_at_ms":0}`} {
		if at, _ := decodeEnumState(raw); !at.IsZero() {
			t.Errorf("%q decoded to %v, want zero", raw, at)
		}
	}
}

func TestSkipEnumerationTiesTheSkipToTheDiscoveryConfig(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	base := config.Source{Name: "gcp", Type: "gcp", Folders: []string{"100", "200"}, Include: []string{"a-*", "b-*"}}
	with := func(f func(*config.Source)) config.Source {
		s := base
		f(&s)
		return s
	}
	tests := []struct {
		name     string
		stored   string // config hash recorded with the enumeration
		src      config.Source
		wantSkip bool
	}{
		{"unchanged skips", discoveryHash(base), base, true},
		{"no stored hash enumerates", "", base, false},
		{"added folder enumerates", discoveryHash(base), with(func(s *config.Source) { s.Folders = []string{"100", "200", "300"} }), false},
		{"added organization enumerates", discoveryHash(base), with(func(s *config.Source) { s.Organizations = []string{"9"} }), false},
		{"widened include enumerates", discoveryHash(base), with(func(s *config.Source) { s.Include = []string{"a-*", "b-*", "c-*"} }), false},
		{"added exclude enumerates", discoveryHash(base), with(func(s *config.Source) { s.Exclude = []string{"x-*"} }), false},
		{"reordered lists skip", discoveryHash(base), with(func(s *config.Source) { s.Folders = []string{"200", "100"}; s.Include = []string{"b-*", "a-*"} }), true},
		{"edited projects alone skips", discoveryHash(base), with(func(s *config.Source) { s.Projects = []string{"extra"} }), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := request{background: true, now: now, staleAfter: time.Hour, state: encodeEnumState(now.Add(-time.Minute), tt.stored)}
			if _, skip := skipEnumeration(req, tt.src); skip != tt.wantSkip {
				t.Errorf("skip = %v, want %v", skip, tt.wantSkip)
			}
		})
	}
}
