package syncer

import (
	"context"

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
// failed, so Scopes missing from the result must not be pruned.
func fetchGCP(src config.Source, due func(scope string) bool) (results []scopeResult, incomplete bool) {
	res := gcp.Fetch(context.Background(), src.Name, gcp.Options{
		Projects: src.Projects, Folders: src.Folders, Organizations: src.Organizations,
		Include: src.Include, Exclude: src.Exclude, QuotaProject: src.QuotaProject,
		Workers: src.Workers, EnvironmentLabels: src.EnvironmentLabels, OSLabel: src.OSLabel,
		Due: due,
	}, gcp.NewClient())
	for _, s := range res.Scopes {
		results = append(results, scopeResult{
			Scope: s.Scope, Status: s.Status, Err: s.Err,
			Observations: s.Observations, RetainZones: s.UnreachableZones, Skipped: s.Skipped,
		})
	}
	return results, res.Incomplete
}
