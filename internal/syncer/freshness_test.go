package syncer_test

import (
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

var freshNow = time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)

func freshCfg(sources ...config.Source) *config.Config {
	return &config.Config{
		Settings: config.Settings{
			StaleAfter: config.Duration{Duration: 12 * time.Hour},
			RetryAfter: config.Duration{Duration: time.Hour},
		},
		Sources: sources,
	}
}

func scope(source, name, status string, attemptAgo, successAgo time.Duration) cache.ScopeStatus {
	s := cache.ScopeStatus{Source: source, Scope: name, Status: status, LastAttempt: freshNow.Add(-attemptAgo)}
	if successAgo >= 0 {
		s.LastSuccess = freshNow.Add(-successAgo)
	}
	return s
}

func key(source, name string) model.ScopeKey { return model.ScopeKey{Source: source, Scope: name} }

func TestFreshnessScopes(t *testing.T) {
	const never = -1 * time.Second
	src := func(name string) config.Source { return config.Source{Name: name, Type: "inventory"} }
	perSource := src("fast")
	perSource.StaleAfter = config.Duration{Duration: time.Hour, Set: true}

	cases := []struct {
		name       string
		cfg        *config.Config
		scope      cache.ScopeStatus
		key        model.ScopeKey
		stale, due bool
	}{
		{"unknown scope is due, not stale", freshCfg(src("a")), cache.ScopeStatus{}, key("a", "missing"), false, true},
		{"fresh ok scope", freshCfg(src("a")), scope("a", "s", model.StatusOK, time.Minute, time.Minute), key("a", "s"), false, false},
		{"exactly at threshold is not stale", freshCfg(src("a")), scope("a", "s", model.StatusOK, 12*time.Hour, 12*time.Hour), key("a", "s"), false, false},
		{"past threshold is stale and due", freshCfg(src("a")), scope("a", "s", model.StatusOK, 13*time.Hour, 13*time.Hour), key("a", "s"), true, true},
		{"failed scope within backoff is stale, not due", freshCfg(src("a")), scope("a", "s", model.StatusFailed, 10*time.Minute, time.Minute), key("a", "s"), true, false},
		{"failed scope past backoff is due", freshCfg(src("a")), scope("a", "s", model.StatusFailed, 2*time.Hour, time.Minute), key("a", "s"), true, true},
		{"failed scope exactly at backoff is due", freshCfg(src("a")), scope("a", "s", model.StatusFailed, time.Hour, time.Minute), key("a", "s"), true, true},
		{"partial scope within backoff is stale, not due", freshCfg(src("a")), scope("a", "s", model.StatusPartial, 10*time.Minute, time.Minute), key("a", "s"), true, false},
		{"partial scope past backoff is due", freshCfg(src("a")), scope("a", "s", model.StatusPartial, 2*time.Hour, time.Minute), key("a", "s"), true, true},
		{"never succeeded is stale", freshCfg(src("a")), scope("a", "s", model.StatusOK, 2*time.Hour, never), key("a", "s"), true, true},
		{"per-source stale_after overrides the default", freshCfg(perSource), scope("fast", "s", model.StatusOK, 2*time.Hour, 2*time.Hour), key("fast", "s"), true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := syncer.NewFreshness(tc.cfg, []cache.ScopeStatus{tc.scope}, freshNow)
			if got := f.ScopeStale(tc.key); got != tc.stale {
				t.Errorf("ScopeStale = %v, want %v", got, tc.stale)
			}
			if got := f.ScopeDue(tc.key); got != tc.due {
				t.Errorf("ScopeDue = %v, want %v", got, tc.due)
			}
		})
	}
}

func TestFreshnessSourceRollup(t *testing.T) {
	fast := config.Source{Name: "d", Type: "gcp", StaleAfter: config.Duration{Duration: time.Hour, Set: true}}
	cfg := freshCfg(config.Source{Name: "a", Type: "gcp"}, config.Source{Name: "b", Type: "gcp"}, config.Source{Name: "c", Type: "gcp"}, fast)
	scopes := []cache.ScopeStatus{
		scope("a", "fresh", model.StatusOK, time.Minute, time.Minute),
		scope("a", "old", model.StatusOK, 13*time.Hour, 13*time.Hour),
		scope("b", "fresh", model.StatusOK, time.Minute, time.Minute),
		scope("c", "failed", model.StatusFailed, 10*time.Minute, time.Minute),
		// Two hours old: stale under d's one-hour stale_after, fresh under the 12h default.
		scope("d", "s", model.StatusOK, 2*time.Hour, 2*time.Hour),
	}
	f := syncer.NewFreshness(cfg, scopes, freshNow)
	for name, want := range map[string]bool{"a": true, "b": false, "c": true, "d": true, "unconfigured": false} {
		if got := f.SourceStale(name); got != want {
			t.Errorf("SourceStale(%q) = %v, want %v", name, got, want)
		}
	}
	if got := f.StaleCount(); got != 3 {
		t.Errorf("StaleCount = %d, want 3", got)
	}
}

func TestFreshnessBackgroundWork(t *testing.T) {
	a := config.Source{Name: "a", Type: "gcp"}
	cases := []struct {
		name   string
		cfg    *config.Config
		scopes []cache.ScopeStatus
		want   bool
	}{
		{"all fresh", freshCfg(a), []cache.ScopeStatus{scope("a", "s", model.StatusOK, time.Minute, time.Minute)}, false},
		{"a due scope", freshCfg(a), []cache.ScopeStatus{scope("a", "s", model.StatusOK, 13*time.Hour, 13*time.Hour)}, true},
		{"only backed-off scopes", freshCfg(a), []cache.ScopeStatus{scope("a", "s", model.StatusFailed, 10*time.Minute, time.Minute)}, false},
		{"configured source with no cached scopes", freshCfg(a, config.Source{Name: "new", Type: "chef_search"}), []cache.ScopeStatus{scope("a", "s", model.StatusOK, time.Minute, time.Minute)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := syncer.NewFreshness(tc.cfg, tc.scopes, freshNow).BackgroundWork(); got != tc.want {
				t.Errorf("BackgroundWork = %v, want %v", got, tc.want)
			}
		})
	}
}
