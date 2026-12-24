package cli

import (
	"errors"
	"fmt"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// loadResult is what loadAll read from the Cache.
type loadResult struct {
	hosts  []model.Host
	scopes []cache.ScopeStatus
	stale  func(model.ScopeKey) bool
	// warning is syncer.Freshness.Warning; empty when nothing is Stale.
	warning string
	// spawned closes when the background Sync this run started has exited; nil
	// when it started none.
	spawned <-chan struct{}
}

// loadAll syncs on first run if the Cache is empty, then returns every merged
// Host with the Scope statuses behind them. A non-zero code means the error
// is already reported.
// syncAll is the Sync an empty Cache is filled with; a test replaces it.
var syncAll = syncer.Sync

func (a *app) loadAll() (loadResult, int) {
	scopes, err := a.cache.Scopes()
	if err != nil {
		return loadResult{}, a.fail(err)
	}
	if len(scopes) == 0 {
		// First run: block on a Sync so "no match" never means "not synced".
		// Wait for a running sync first; it may fill the Cache for us.
		l, _, code := a.acquireForeground()
		if l == nil {
			return loadResult{}, code
		}
		defer l.Release()
		if scopes, err = a.cache.Scopes(); err != nil {
			return loadResult{}, a.fail(err)
		}
	}
	if len(scopes) == 0 {
		fmt.Fprintln(a.err, "hh: cache is empty, syncing...")
		reports, err := syncAll(a.cfg, a.cache, nil, a.now())
		if err != nil {
			return loadResult{}, a.fail(err)
		}
		for _, r := range reports {
			fmt.Fprintln(a.err, r.Line())
		}
		if scopes, err = a.cache.Scopes(); err != nil {
			return loadResult{}, a.fail(err)
		}
		synced := false
		for _, s := range scopes {
			if s.Status != model.StatusFailed {
				synced = true
			}
		}
		if !synced {
			return loadResult{}, a.fail(errors.New("nothing synced"))
		}
	}

	loaded, due, err := a.readCache()
	if err != nil {
		return loadResult{}, a.fail(err)
	}
	if a.cfg.Settings.AutoSync && due {
		loaded.spawned = a.spawnBackgroundSync()
	}
	return loaded, ExitOK
}

// readCache reads the merged Hosts and what is Stale from the Cache, and
// reports whether a background Sync has work to do. It never starts one: the
// Picker calls it again when a Sync ends.
func (a *app) readCache() (loaded loadResult, due bool, err error) {
	scopes, err := a.cache.Scopes()
	if err != nil {
		return loadResult{}, false, err
	}
	merged, err := a.cache.Hosts()
	if err != nil {
		return loadResult{}, false, err
	}
	fresh, err := syncer.LoadFreshness(a.cfg, a.cache, a.now())
	if err != nil {
		return loadResult{}, false, err
	}
	markStale(merged, fresh.ScopeStale)
	return loadResult{hosts: merged, scopes: scopes, stale: fresh.ScopeStale, warning: fresh.Warning()}, fresh.BackgroundWork(), nil
}
