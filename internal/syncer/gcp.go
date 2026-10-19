package syncer

import (
	"context"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// scopeResult is one Scope's outcome from any Source adapter.
type scopeResult struct {
	Scope        string
	Status       string
	Err          string
	Observations []model.Observation
	// RetainZones lists GCP zones whose previously cached Observations
	// survive a partial result.
	RetainZones []string
	// Skipped means the adapter did not fetch the Scope because it was not
	// due; the Cache keeps it as it is.
	Skipped bool
}

// retain reports which stored Observations a partial result must keep.
func (r scopeResult) retain() func(model.Observation) bool {
	if r.Status != model.StatusPartial || len(r.RetainZones) == 0 {
		return nil
	}
	zones := map[string]bool{}
	for _, z := range r.RetainZones {
		zones[z] = true
	}
	return func(o model.Observation) bool { return zones[o.Attributes["zone"]] }
}

// fetchGCP lists a GCP Source. incomplete is true when project enumeration
// failed or was skipped, so Scopes missing from the result must not be
// pruned. enumerated is true when every folder and organization was
// enumerated successfully. A non-nil known replaces enumeration.
func fetchGCP(src config.Source, due model.ScopeFilter, known []string, skipEnum bool) (results []scopeResult, incomplete, enumerated bool) {
	res := gcp.Fetch(context.Background(), src.Name, gcp.Options{
		Projects: src.Projects, Folders: src.Folders, Organizations: src.Organizations,
		Include: src.Include, Exclude: src.Exclude, QuotaProject: src.QuotaProject,
		Workers: src.Workers, EnvironmentLabels: src.EnvironmentLabels, OSLabel: src.OSLabel,
		Due: due, SkipEnumeration: skipEnum, KnownProjects: known,
	}, gcp.NewClient())
	for _, s := range res.Scopes {
		results = append(results, scopeResult{
			Scope: s.Scope, Status: s.Status, Err: s.Err,
			Observations: s.Observations, RetainZones: s.UnreachableZones, Skipped: s.Skipped,
		})
	}
	return results, res.Incomplete, res.Enumerated
}

// skipEnumeration reports whether a background Sync may reuse the cached
// project Scopes of a GCP Source instead of enumerating its folders and
// organizations, and returns those projects. It may when the last successful
// enumeration is younger than the Source's stale threshold and no cached
// project Scope has failed.
func skipEnumeration(cfg *config.Config, c *cache.Cache, src config.Source, scopes []cache.ScopeStatus, now time.Time) (known []string, skip bool, err error) {
	if src.Type != "gcp" || len(src.Folders)+len(src.Organizations) == 0 {
		return nil, false, nil
	}
	at, err := c.EnumeratedAt(src.Name)
	age := now.Sub(at) // negative after clock skew: enumerate
	if err != nil || at.IsZero() || age < 0 || age >= staleThreshold(cfg, src) {
		return nil, false, err
	}
	for _, s := range scopes {
		if s.Source != src.Name || strings.HasPrefix(s.Scope, "folders/") || strings.HasPrefix(s.Scope, "organizations/") {
			continue
		}
		if s.Status == model.StatusFailed {
			return nil, false, nil
		}
		known = append(known, s.Scope)
	}
	return known, true, nil
}
