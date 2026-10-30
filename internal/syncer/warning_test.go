package syncer_test

import (
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

func failing(source, name, status, msg string, attemptAgo, successAgo time.Duration) cache.ScopeStatus {
	s := scope(source, name, status, attemptAgo, successAgo)
	s.Error = msg
	return s
}

func TestFreshnessWarning(t *testing.T) {
	const never = -1 * time.Second
	src := func(name string) config.Source { return config.Source{Name: name, Type: "inventory"} }
	cfg := freshCfg(src("gcp"), src("chef"), src("inv"))

	cases := []struct {
		name   string
		scopes []cache.ScopeStatus
		want   string
	}{
		{"nothing stale", []cache.ScopeStatus{scope("gcp", "p", model.StatusOK, time.Minute, time.Minute)}, ""},
		{"failed names the cause and the last success",
			[]cache.ScopeStatus{failing("gcp", "etsy-prod", model.StatusFailed, "credentials expired or revoked; run `gcloud auth application-default login`", 3*time.Hour, 2*24*time.Hour)},
			"gcp/etsy-prod sync failed 3h ago, last succeeded 2d ago: credentials expired or revoked; run `gcloud auth application-default login`"},
		{"failed and never succeeded",
			[]cache.ScopeStatus{failing("chef", "srv", model.StatusFailed, "HTTP 500", 5*time.Minute, never)},
			"chef/srv sync failed 5m ago, never succeeded: HTTP 500"},
		{"partial is named as partial",
			[]cache.ScopeStatus{failing("chef", "srv", model.StatusPartial, "page 3 failed", 20*time.Minute, 2*time.Hour)},
			"chef/srv sync was partial 20m ago, last succeeded 2h ago: page 3 failed"},
		{"old with no failure says when a sync last succeeded",
			[]cache.ScopeStatus{scope("inv", "a.ini", model.StatusOK, 13*time.Hour, 13*time.Hour)},
			"inv/a.ini not synced since 13h ago"},
		{"error text is one line",
			[]cache.ScopeStatus{failing("gcp", "p", model.StatusFailed, "first\nsecond", time.Minute, time.Hour)},
			"gcp/p sync failed 1m ago, last succeeded 1h ago: first second"},
		{"failed outranks partial outranks old, rest are counted",
			[]cache.ScopeStatus{
				scope("inv", "a.ini", model.StatusOK, 13*time.Hour, 13*time.Hour),
				failing("chef", "srv", model.StatusPartial, "page 3 failed", time.Hour, time.Hour),
				failing("gcp", "p", model.StatusFailed, "boom", time.Hour, time.Hour),
			},
			"gcp/p sync failed 1h ago, last succeeded 1h ago: boom (+2 more; run `hh sources`)"},
		{"same kind: the oldest last success first",
			[]cache.ScopeStatus{
				failing("chef", "new", model.StatusFailed, "x", time.Hour, time.Hour),
				failing("gcp", "old", model.StatusFailed, "y", time.Hour, 3*24*time.Hour),
			},
			"gcp/old sync failed 1h ago, last succeeded 3d ago: y (+1 more; run `hh sources`)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := syncer.NewFreshness(cfg, tc.scopes, freshNow)
			if got := f.Warning(); got != tc.want {
				t.Errorf("Warning() =\n %q\nwant\n %q", got, tc.want)
			}
		})
	}
}
