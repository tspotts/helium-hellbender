package syncer

import (
	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/inventory"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// request is what Sync tells an adapter about one Source's fetch.
type request struct {
	due      model.ScopeFilter // nil: every Scope is Due
	known    []string          // cached GCP projects, used when skipEnum is set
	skipEnum bool
	state    string // what the adapter last asked Sync to record; opaque to Sync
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
}

type gcpAdapter struct{}

func (gcpAdapter) fetch(src config.Source, req request) fetched {
	return fetchGCP(src, req.due, req.known, req.skipEnum)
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
	return fetched{Fetched: inventory.Fetch(src.Name, src.Paths, inventory.Options{
		EnvironmentVar: src.EnvironmentVar, OSVar: src.OSVar,
	}, req.due)}
}
