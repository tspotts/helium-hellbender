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
	// Warnings are "<scope>: <message>" for Scopes that synced ok with caveats.
	Warnings []string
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
	for _, w := range r.Warnings {
		s += "\n  warning: " + w
	}
	return s
}

// Sync pulls the given Sources (all when names is empty) into the Cache.
func Sync(cfg *config.Config, c *cache.Cache, names []string, now time.Time) ([]Report, error) {
	return sync(cfg, c, names, now, nil)
}

// SyncDue is the background Sync: it syncs only Scopes that are Stale and
// not backed off after a recent failure (see Due).
func SyncDue(cfg *config.Config, c *cache.Cache, now time.Time) ([]Report, error) {
	scopes, err := c.Scopes()
	if err != nil {
		return nil, err
	}
	return sync(cfg, c, nil, now, dueFunc(cfg, scopes, now))
}

// PruneRemoved drops the cached data of Sources no longer in the config.
func PruneRemoved(cfg *config.Config, c *cache.Cache) error {
	names := make([]string, 0, len(cfg.Sources))
	for _, src := range cfg.Sources {
		names = append(names, src.Name)
	}
	return c.PruneSources(names)
}

// Due reports whether a background Sync has anything to do: some Scope is
// Stale and not within its retry_after backoff, or a configured Source has no
// Scopes in the Cache yet (added after the first Sync).
func Due(cfg *config.Config, scopes []cache.ScopeStatus, now time.Time) bool {
	cached := map[string]bool{}
	for _, s := range scopes {
		cached[s.Source] = true
	}
	for _, src := range cfg.Sources {
		if !cached[src.Name] {
			return true
		}
	}
	due := dueFunc(cfg, scopes, now)
	for _, s := range scopes {
		if due(s.Source, s.Scope) {
			return true
		}
	}
	return false
}

// dueFunc reports whether a Scope should be synced by a background Sync.
// Scopes not yet in the Cache are always due.
func dueFunc(cfg *config.Config, scopes []cache.ScopeStatus, now time.Time) func(source, scope string) bool {
	stale := StaleFunc(cfg, scopes, now)
	type key struct{ s, sc string }
	idx := map[key]cache.ScopeStatus{}
	for _, s := range scopes {
		idx[key{s.Source, s.Scope}] = s
	}
	return func(source, scope string) bool {
		st, ok := idx[key{source, scope}]
		if !ok {
			return true
		}
		if !stale(source, scope) {
			return false
		}
		backedOff := st.Status != model.StatusOK && now.Sub(st.LastAttempt) < cfg.Settings.RetryAfter.Duration
		return !backedOff
	}
}

// sync pulls the named Sources; when due is non-nil, results for Scopes it
// rejects are not fetched by the adapters (kept as they are in the Cache).
func sync(cfg *config.Config, c *cache.Cache, names []string, now time.Time, due func(source, scope string) bool) ([]Report, error) {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var reports []Report
	for _, src := range cfg.Sources {
		if len(want) > 0 && !want[src.Name] {
			continue
		}
		var dueScope model.ScopeFilter
		if due != nil {
			name := src.Name
			dueScope = func(scope string) bool { return due(name, scope) }
		}
		var known []string
		var skipEnum bool
		if due != nil {
			scopes, err := c.Scopes()
			if err != nil {
				return nil, err
			}
			if known, skipEnum, err = skipEnumeration(cfg, c, src, scopes, now); err != nil {
				return nil, err
			}
		}
		results, incomplete, enumerated := fetch(src, dueScope, known, skipEnum)
		rep := Report{Source: src.Name, Scopes: len(results)}
		keep := make([]string, 0, len(results))
		for _, res := range results {
			keep = append(keep, res.Scope)
			if res.Skipped {
				rep.Scopes--
				continue
			}
			// The Source type ranks Observations when merging Hosts.
			for i := range res.Observations {
				res.Observations[i].SourceType = src.Type
			}
			if err := c.ApplyScopeRetaining(src.Name, res.Scope, res.Status, res.Err, res.Observations, now, res.retain()); err != nil {
				return nil, err
			}
			rep.Hosts += len(res.Observations)
			if res.Status == model.StatusOK && res.Err != "" {
				rep.Warnings = append(rep.Warnings, res.Scope+": "+res.Err)
			}
			switch res.Status {
			case model.StatusFailed:
				rep.Failed++
				rep.Errors = append(rep.Errors, res.Scope+": "+res.Err)
			case model.StatusPartial:
				rep.Partial++
				rep.Errors = append(rep.Errors, res.Scope+": "+res.Err)
			}
		}
		// Record the enumeration only once its results are in the Cache.
		if enumerated {
			if err := c.SetEnumeratedAt(src.Name, now); err != nil {
				return nil, err
			}
		}
		// Scopes that no longer exist (a glob stopped matching) are dropped.
		if !incomplete {
			if err := c.PruneScopes(src.Name, keep); err != nil {
				return nil, err
			}
		}
		if due != nil && rep.Scopes == 0 {
			continue
		}
		reports = append(reports, rep)
	}
	return reports, nil
}

// fetch runs the adapter for one configured Source. incomplete means the
// set of Scopes is not authoritative (GCP project enumeration failed), so
// absent Scopes must not be pruned.
func fetch(src config.Source, due model.ScopeFilter, known []string, skipEnum bool) (results []scopeResult, incomplete, enumerated bool) {
	switch src.Type {
	case "gcp":
		return fetchGCP(src, due, known, skipEnum)
	case "chef":
		r := chef.Fetch(src.Name, chef.Options{
			Profile: src.Profile, Config: src.Config, Knife: src.Knife, Query: src.Query,
			Due: due,
		})
		return []scopeResult{{Scope: r.Scope, Status: r.Status, Err: r.Err, Observations: r.Observations, Skipped: r.Skipped}}, false, false
	}
	for _, r := range inventory.Fetch(src.Name, src.Paths, inventory.Options{
		EnvironmentVar: src.EnvironmentVar, OSVar: src.OSVar, Due: due,
	}) {
		results = append(results, scopeResult{Scope: r.Scope, Status: r.Status, Err: r.Err, Observations: r.Observations, Skipped: r.Skipped})
	}
	return results, false, false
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
		threshold[src.Name] = staleThreshold(cfg, src)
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

// staleThreshold is how old a Source's data may get before it is Stale.
func staleThreshold(cfg *config.Config, src config.Source) time.Duration {
	if src.StaleAfter.Set {
		return src.StaleAfter.Duration
	}
	return cfg.Settings.StaleAfter.Duration
}
