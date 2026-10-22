package syncer

import (
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/inventory"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/relbase"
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
}

// adapter fetches one configured Source. Sync alone stamps SourceType on
// what it returns.
type adapter interface {
	fetch(src config.Source, req request) fetched
}

// adapters maps a Source type to its adapter. Adding a Source type adds one
// entry here.
var adapters = map[string]adapter{
	"gcp":       gcpAdapter{},
	"chef":      chefAdapter{},
	"inventory": inventoryAdapter{},
	"relbase":   relbaseAdapter{},
}

type gcpAdapter struct{}

func (gcpAdapter) fetch(src config.Source, req request) fetched {
	return fetchGCP(src, req)
}

type chefAdapter struct{}

func (chefAdapter) fetch(src config.Source, req request) fetched {
	return fetched{Fetched: chef.Fetch(src.Name, chef.Options{
		Profile: src.Profile, Config: src.Config, Knife: src.Knife, Query: src.Query,
		Due: req.due,
	})}
}

type inventoryAdapter struct{}

func (inventoryAdapter) fetch(src config.Source, req request) fetched {
	return fetched{Fetched: inventory.Fetch(src.Name, src.Paths, req.due)}
}

type relbaseAdapter struct{}

func (relbaseAdapter) fetch(src config.Source, req request) fetched {
	return fetched{Fetched: relbase.Fetch(src.Name, relbase.Options{URL: src.URL, Query: src.Query, Due: req.due})}
}
