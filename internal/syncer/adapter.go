package syncer

import (
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/inventory"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/relbase"
	"github.com/tspotts/helium-hellbender/internal/sample"
)

// request is what Sync tells an adapter about one Source's fetch.
type request struct {
	due   model.ScopeFilter // nil: every Scope is Due
	state string            // what the adapter last asked Sync to record; opaque to Sync
	now   time.Time
	// background is set for a background Sync. The rest are what an adapter
	// needs to decide how much of the Source it may skip then.
	background bool
	cached     []cache.ScopeStatus // this Source's Scopes in the Cache
	staleAfter time.Duration       // the Source's Stale threshold
	// progress, when set, hears how many Scopes the adapter will fetch, then
	// each as it finishes. It may be called from several goroutines.
	progress func(model.Progress)
}

func (r request) report(p model.Progress) {
	if r.progress != nil {
		r.progress(p)
	}
}

// reportOne is the progress of a Source with a single Scope that is fetched
// in one call: planned before the fetch, finished after it.
func (r request) reportOne(src config.Source, fetch func() model.Fetched) model.Fetched {
	if r.due == nil || r.due(src.Name) {
		r.report(model.Progress{Source: src.Name, Planned: 1})
	}
	f := fetch()
	for _, res := range f.Results {
		r.report(model.Progress{Source: src.Name, Scope: res})
	}
	return f
}

// adapter fetches one configured Source. Sync alone stamps SourceType on
// what it returns.
type adapter interface {
	fetch(src config.Source, req request) fetched
	// sample is the fetch-only path of `hh sample`: the same transport, with
	// the decoded responses kept instead of rendered.
	sample(src config.Source, req SampleRequest, e *engine.Engine) (SampleResult, error)
	// checkView is one sampled Host's response as the Templates of src would
	// see it after a Sync (`hh config check`).
	checkView(src config.Source, data any) any
	// pathView is the data a `fields` path addresses, and pathStyle the syntax
	// the Sample prints those paths in (`hh sample`).
	pathView(data any) any
	pathStyle() sample.Style
}

// plainView is the Sample view of a Source whose Templates see the response
// itself and whose paths are dotted.
type plainView struct{}

func (plainView) checkView(_ config.Source, data any) any { return data }
func (plainView) pathView(data any) any                   { return data }
func (plainView) pathStyle() sample.Style                 { return sample.Dotted }

// adapters maps a Source type to its adapter. Adding a Source type adds one
// entry here.
var adapters = map[string]adapter{
	"gcp":       gcpAdapter{},
	"chef":      chefAdapter{},
	"inventory": inventoryAdapter{},
	"relbase":   relbaseAdapter{},
}

type gcpAdapter struct{ plainView }

func (gcpAdapter) checkView(src config.Source, data any) any {
	fields := src.GCPFields()
	if len(src.InventoryPackages) > 0 {
		fields = gcp.WithJoinFields(fields) // Sync reads id and zone too
	}
	return gcp.KeepInventory(gcp.Project(data, fields), data, src.InventoryPackages)
}

func (gcpAdapter) pathStyle() sample.Style { return sample.Slashed }

func (gcpAdapter) fetch(src config.Source, req request) fetched {
	return fetchGCP(src, req)
}

// resolveChefCredentials is chef.ResolveCredentials; a test replaces it to see
// whether credentials were touched.
var resolveChefCredentials = chef.ResolveCredentials

type chefAdapter struct{}

func (chefAdapter) checkView(src config.Source, data any) any {
	if n, ok := data.(map[string]any); ok {
		return chef.ApplyFields(chef.NodeView(n), src.ChefFields())
	}
	return data
}

func (c chefAdapter) pathView(data any) any {
	if n, ok := data.(map[string]any); ok {
		return chef.NodeView(n)
	}
	return data
}

func (chefAdapter) pathStyle() sample.Style { return sample.Dotted }

func (chefAdapter) fetch(src config.Source, req request) fetched {
	return fetched{Fetched: req.reportOne(src, func() model.Fetched {
		if req.due != nil && !req.due(src.Name) {
			// Not Due: leave the Scope alone, without touching the key or CA files.
			return model.Fetched{Exists: []string{src.Name}, Authoritative: true}
		}
		creds, err := resolveChefCredentials(chef.CredentialsInput{
			ClientName: src.ClientName, ClientKey: src.ClientKey, ServerURL: src.ChefServerURL,
			Profile: src.Profile, SSLCAFile: src.SSLCAFile,
		}, chef.EnvFromOS())
		if err != nil {
			return failedScope(src.Name, err, req.due)
		}
		e, err := engine.New(src.TemplateSpec())
		if err != nil {
			return failedScope(src.Name, err, req.due)
		}
		return chef.Fetch(src.Name, chef.Options{Creds: creds, Query: src.Query, Due: req.due,
			Fields: src.ChefFields(), Engine: e})
	})}
}

// failedScope is a Source whose one Scope failed before any fetch: it exists,
// is authoritative for nothing new, and so is Stale. A Scope that is not Due
// is left alone.
func failedScope(source string, err error, due model.ScopeFilter) model.Fetched {
	out := model.Fetched{Exists: []string{source}, Authoritative: true}
	if due != nil && !due(source) {
		return out
	}
	out.Results = []model.ScopeResult{{Scope: source, Status: model.StatusFailed, Err: err.Error()}}
	return out
}

type inventoryAdapter struct{ plainView }

func (inventoryAdapter) fetch(src config.Source, req request) fetched {
	// Reading local files is quick, so the Scopes are planned and finished
	// together once they are read.
	e, err := engine.New(src.TemplateSpec())
	if err != nil {
		return fetched{Fetched: failedScope(src.Name, err, req.due)}
	}
	f := inventory.Fetch(src.Name, src.Paths, req.due, e)
	req.report(model.Progress{Source: src.Name, Planned: len(f.Results)})
	for _, res := range f.Results {
		req.report(model.Progress{Source: src.Name, Scope: res})
	}
	return fetched{Fetched: f}
}

type relbaseAdapter struct{ plainView }

func (relbaseAdapter) fetch(src config.Source, req request) fetched {
	e, err := engine.New(src.TemplateSpec())
	if err != nil {
		return fetched{Fetched: failedScope(src.Name, err, req.due)}
	}
	return fetched{Fetched: req.reportOne(src, func() model.Fetched {
		return relbase.Fetch(src.Name, relbase.Options{URL: src.URL, Query: src.Query, Due: req.due}, e)
	})}
}
