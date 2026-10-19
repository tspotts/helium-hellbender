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
	// staleCount is the number of Scopes for which stale is true.
	staleCount int
}

// loadAll syncs on first run if the Cache is empty, then returns every merged
// Host with the Scope statuses behind them. A non-zero code means the error
// is already reported.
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
		fmt.Fprintln(a.err, "sshf: cache is empty, syncing...")
		reports, err := syncer.Sync(a.cfg, a.cache, nil, a.now())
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

	merged, err := a.cache.Hosts()
	if err != nil {
		return loadResult{}, a.fail(err)
	}
	stale := syncer.StaleFunc(a.cfg, scopes, a.now())
	if a.cfg.Settings.AutoSync && syncer.Due(a.cfg, scopes, a.now()) {
		a.spawnBackgroundSync()
	}
	markStale(merged, stale)
	staleCount := 0
	for _, sc := range scopes {
		if stale(model.ScopeKey{Source: sc.Source, Scope: sc.Scope}) {
			staleCount++
		}
	}
	return loadResult{hosts: merged, scopes: scopes, stale: stale, staleCount: staleCount}, ExitOK
}
