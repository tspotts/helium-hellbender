// Package syncer runs Source adapters and applies their results to the Cache.
package syncer

import (
	"fmt"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/inventory"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Report summarizes one Source's sync.
type Report struct {
	Source  string
	Scopes  int
	Failed  int
	Partial int
	Hosts   int
	Errors  []string // "<scope>: <message>" for each failed or partial Scope
}

// OK reports whether every Scope synced cleanly.
func (r Report) OK() bool { return r.Failed == 0 && r.Partial == 0 }

// AllFailed reports whether no Scope of the Source synced.
func (r Report) AllFailed() bool { return r.Scopes > 0 && r.Failed == r.Scopes }

// Line is the one-line summary printed by `sshf sync`.
func (r Report) Line() string {
	state := "ok"
	switch {
	case r.AllFailed():
		state = "failed"
	case !r.OK():
		state = "partial"
	}
	s := fmt.Sprintf("%s: %s (%d scopes, %d hosts)", r.Source, state, r.Scopes, r.Hosts)
	for _, e := range r.Errors {
		s += "\n  " + e
	}
	return s
}

// Sync pulls the given Sources (all when names is empty) into the Cache.
func Sync(cfg *config.Config, c *cache.Cache, names []string, now time.Time) ([]Report, error) {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var reports []Report
	for _, src := range cfg.Sources {
		if len(want) > 0 && !want[src.Name] {
			continue
		}
		results, incomplete := fetch(src)
		rep := Report{Source: src.Name, Scopes: len(results)}
		keep := make([]string, 0, len(results))
		for _, res := range results {
			keep = append(keep, res.Scope)
			// The Source type ranks Observations when merging Hosts.
			for i := range res.Observations {
				res.Observations[i].SourceType = src.Type
			}
			if err := c.ApplyScopeRetaining(src.Name, res.Scope, res.Status, res.Err, res.Observations, now, res.retain()); err != nil {
				return nil, err
			}
			rep.Hosts += len(res.Observations)
			switch res.Status {
			case model.StatusFailed:
				rep.Failed++
				rep.Errors = append(rep.Errors, res.Scope+": "+res.Err)
			case model.StatusPartial:
				rep.Partial++
				rep.Errors = append(rep.Errors, res.Scope+": "+res.Err)
			}
		}
		// Scopes that no longer exist (a glob stopped matching) are dropped.
		if !incomplete {
			if err := c.PruneScopes(src.Name, keep); err != nil {
				return nil, err
			}
		}
		reports = append(reports, rep)
	}
	return reports, nil
}

// fetch runs the adapter for one configured Source. incomplete means the
// set of Scopes is not authoritative (GCP project enumeration failed), so
// absent Scopes must not be pruned.
func fetch(src config.Source) (results []scopeResult, incomplete bool) {
	switch src.Type {
	case "gcp":
		return fetchGCP(src)
	case "chef":
		r := chef.Fetch(src.Name, chef.Options{
			Profile: src.Profile, Config: src.Config, Knife: src.Knife, Query: src.Query,
		})
		return []scopeResult{{Scope: r.Scope, Status: r.Status, Err: r.Err, Observations: r.Observations}}, false
	}
	for _, r := range inventory.Fetch(src.Name, src.Paths, inventory.Options{
		EnvironmentVar: src.EnvironmentVar, OSVar: src.OSVar,
	}) {
		results = append(results, scopeResult{Scope: r.Scope, Status: r.Status, Err: r.Err, Observations: r.Observations})
	}
	return results, false
}

// StaleFunc returns a predicate reporting whether a Scope is Stale: older
// than its threshold, or its last Sync failed or was partial.
func StaleFunc(cfg *config.Config, scopes []cache.ScopeStatus, now time.Time) func(source, scope string) bool {
	type key struct{ s, sc string }
	idx := map[key]cache.ScopeStatus{}
	for _, s := range scopes {
		idx[key{s.Source, s.Scope}] = s
	}
	threshold := map[string]time.Duration{}
	for _, src := range cfg.Sources {
		d := cfg.Settings.StaleAfter.Duration
		if src.StaleAfter.Set {
			d = src.StaleAfter.Duration
		}
		threshold[src.Name] = d
	}
	return func(source, scope string) bool {
		s, ok := idx[key{source, scope}]
		if !ok {
			return false
		}
		if s.Status != model.StatusOK || s.LastSuccess.IsZero() {
			return true
		}
		return now.Sub(s.LastSuccess) > threshold[source]
	}
}
