package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// retain reports which stored Observations a partial result must keep.
func retain(r model.ScopeResult) func(model.Observation) bool {
	if r.Status != model.StatusPartial || len(r.UnreachableZones) == 0 {
		return nil
	}
	zones := map[string]bool{}
	for _, z := range r.UnreachableZones {
		zones[z] = true
	}
	return func(o model.Observation) bool { return zones[o.Attributes["zone"]] }
}

// fetchGCP lists a GCP Source. incomplete is true when project enumeration
// failed or was skipped, so Scopes missing from the result must not be
// pruned. enumerated is true when every folder and organization was
// enumerated successfully. A non-nil known replaces enumeration.
func fetchGCP(src config.Source, due model.ScopeFilter, known []string, skipEnum bool) (results []model.ScopeResult, incomplete, enumerated bool) {
	res := gcp.Fetch(context.Background(), src.Name, gcp.Options{
		Projects: src.Projects, Folders: src.Folders, Organizations: src.Organizations,
		Include: src.Include, Exclude: src.Exclude, QuotaProject: src.QuotaProject,
		Workers: src.Workers, EnvironmentLabels: src.EnvironmentLabels, OSLabel: src.OSLabel,
		Due: due, SkipEnumeration: skipEnum, KnownProjects: known,
	}, gcp.NewClient())
	return res.Scopes, res.Incomplete, res.Enumerated
}

// discoveryHash fingerprints the config that decides which projects
// enumeration finds: folders, organizations, include and exclude. Explicit
// projects are merged on every run, so they are left out. Each list is a set
// (order carries no meaning), so it is sorted first and reordering a list does
// not force an enumeration.
func discoveryHash(src config.Source) string {
	sorted := func(l []string) []string {
		l = append([]string{}, l...)
		sort.Strings(l)
		return l
	}
	b, _ := json.Marshal([][]string{sorted(src.Folders), sorted(src.Organizations), sorted(src.Include), sorted(src.Exclude)})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// skipEnumeration reports whether a background Sync may reuse the cached
// project Scopes of a GCP Source instead of enumerating its folders and
// organizations, and returns those projects. It may when the last successful
// enumeration is younger than the given stale threshold (the Source's), was made under the
// Source's current discovery config, and no cached project Scope has failed.
func skipEnumeration(threshold time.Duration, c *cache.Cache, src config.Source, scopes []cache.ScopeStatus, now time.Time) (known []string, skip bool, err error) {
	if src.Type != "gcp" || len(src.Folders)+len(src.Organizations) == 0 {
		return nil, false, nil
	}
	at, err := c.EnumeratedAt(src.Name)
	age := now.Sub(at) // negative after clock skew: enumerate
	if err != nil || at.IsZero() || age < 0 || age >= threshold {
		return nil, false, err
	}
	if have, err := c.EnumeratedConfig(src.Name); err != nil || have != discoveryHash(src) {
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
