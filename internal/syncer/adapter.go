package syncer

import (
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// request is what Sync tells an adapter about one Source's fetch.
type request struct {
	due      model.ScopeFilter // nil: every Scope is Due
	known    []string          // cached GCP projects, used when skipEnum is set
	skipEnum bool
}

// adapter fetches one configured Source. Sync alone stamps SourceType on
// what it returns.
type adapter interface {
	fetch(src config.Source, req request) fetched
}

// adapters maps a Source type to its adapter. Adding a Source type adds one
// entry here.
var adapters = map[string]adapter{}
