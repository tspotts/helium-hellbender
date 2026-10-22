package syncer

import (
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/inventory"
	"github.com/tspotts/helium-hellbender/internal/model"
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
// what it returns, using kind: the Source kind that ranks its Observations,
// which two Source types may share (both Chef types are "chef").
type adapter interface {
	fetch(src config.Source, req request) fetched
	kind() string
}

// adapters maps a Source type to its adapter. Adding a Source type adds one
// entry here.
var adapters = map[string]adapter{
	"gcp":         gcpAdapter{},
	"chef_search": chefAdapter{},
	"chef_list":   chefAdapter{list: true},
	"inventory":   inventoryAdapter{},
}

type gcpAdapter struct{}

func (gcpAdapter) fetch(src config.Source, req request) fetched {
	return fetchGCP(src, req)
}

func (gcpAdapter) kind() string { return "gcp" }

// chefAdapter fetches a Chef server by search, or by node list when list is set.
type chefAdapter struct{ list bool }

func (a chefAdapter) fetch(src config.Source, req request) fetched {
	fetch := chef.Fetch
	if a.list {
		fetch = chef.FetchList
	}
	return fetched{Fetched: fetch(src.Name, chef.Options{
		Profile: src.Profile, Config: src.Config, Knife: src.Knife, Query: src.Query,
		Due: req.due,
	})}
}

func (chefAdapter) kind() string { return "chef" }

type inventoryAdapter struct{}

func (inventoryAdapter) fetch(src config.Source, req request) fetched {
	return fetched{Fetched: inventory.Fetch(src.Name, src.Paths, req.due)}
}

func (inventoryAdapter) kind() string { return "inventory" }
