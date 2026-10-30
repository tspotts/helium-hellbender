package syncer

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Freshness is a snapshot of which Scopes are Stale and which are Due at one
// instant. Every caller asks it, so they cannot disagree.
type Freshness struct {
	cfg    *config.Config
	now    time.Time
	scopes map[model.ScopeKey]cache.ScopeStatus
	order  []model.ScopeKey
	// refetch names Sources whose fetch fingerprint (Exclusion, query or url)
	// changed since their cached data was synced; all their Scopes are Stale
	// until a Sync fetches them again.
	refetch map[string]bool
}

// LoadFreshness snapshots the Cache's Scope statuses and fetch changes
// (FetchChanges) against the config at now.
func LoadFreshness(cfg *config.Config, c *cache.Cache, now time.Time) (*Freshness, error) {
	scopes, err := c.Scopes()
	if err != nil {
		return nil, err
	}
	changed, err := FetchChanges(cfg, c)
	if err != nil {
		return nil, err
	}
	f := NewFreshness(cfg, scopes, now)
	f.refetch = changed
	return f, nil
}

// NewFreshness snapshots the given Scope statuses against the config at now.
func NewFreshness(cfg *config.Config, scopes []cache.ScopeStatus, now time.Time) *Freshness {
	f := &Freshness{cfg: cfg, now: now, scopes: map[model.ScopeKey]cache.ScopeStatus{}}
	for _, s := range scopes {
		k := model.ScopeKey{Source: s.Source, Scope: s.Scope}
		f.scopes[k] = s
		f.order = append(f.order, k)
	}
	return f
}

// ScopeStale reports whether a Scope is Stale: older than its threshold, its
// last Sync failed or was partial, or its Source's Exclusion, query or url
// changed since. A Scope not in the Cache is not Stale.
func (f *Freshness) ScopeStale(k model.ScopeKey) bool {
	s, ok := f.scopes[k]
	if !ok {
		return false
	}
	if s.Status != model.StatusOK || s.LastSuccess.IsZero() || f.refetch[k.Source] {
		return true
	}
	return f.now.Sub(s.LastSuccess) > f.threshold(k.Source)
}

// ScopeDue reports whether a background Sync should fetch a Scope: it is
// Stale and not within its retry backoff after a recent failure, or it has
// never been cached.
func (f *Freshness) ScopeDue(k model.ScopeKey) bool {
	s, ok := f.scopes[k]
	if !ok {
		return true
	}
	if !f.ScopeStale(k) {
		return false
	}
	backedOff := s.Status != model.StatusOK && f.now.Sub(s.LastAttempt) < f.cfg.Settings.RetryAfter.Duration
	return !backedOff
}

// SourceStale reports whether any cached Scope of the Source is Stale.
func (f *Freshness) SourceStale(name string) bool {
	for _, k := range f.order {
		if k.Source == name && f.ScopeStale(k) {
			return true
		}
	}
	return false
}

// StaleCount is the number of cached Scopes that are Stale.
func (f *Freshness) StaleCount() int {
	n := 0
	for _, k := range f.order {
		if f.ScopeStale(k) {
			n++
		}
	}
	return n
}

// Warning is the one-line account of why cached data may be outdated, or ""
// when no Scope is Stale. It names the most actionable Scope in full (a failed
// Sync before a partial one before one that is only old, then the oldest last
// success) and counts the rest. The CLI and the Picker both print it.
func (f *Freshness) Warning() string {
	var stale []model.ScopeKey
	for _, k := range f.order {
		if f.ScopeStale(k) {
			stale = append(stale, k)
		}
	}
	if len(stale) == 0 {
		return ""
	}
	sort.SliceStable(stale, func(i, j int) bool {
		a, b := f.scopes[stale[i]], f.scopes[stale[j]]
		if ra, rb := warnRank(a.Status), warnRank(b.Status); ra != rb {
			return ra < rb
		}
		return a.LastSuccess.Before(b.LastSuccess)
	})
	msg := f.describe(f.scopes[stale[0]])
	if n := len(stale) - 1; n > 0 {
		msg += fmt.Sprintf(" (+%d more; run `hh sources`)", n)
	}
	return msg
}

// warnRank orders Scope statuses for Warning: failed, then partial, then the
// rest.
func warnRank(status string) int {
	switch status {
	case model.StatusFailed:
		return 0
	case model.StatusPartial:
		return 1
	}
	return 2
}

// describe is Warning's sentence for one Stale Scope.
func (f *Freshness) describe(s cache.ScopeStatus) string {
	name := s.Source + "/" + s.Scope
	since := "never succeeded"
	if !s.LastSuccess.IsZero() {
		since = "last succeeded " + f.age(s.LastSuccess) + " ago"
	}
	cause := strings.Join(strings.Fields(s.Error), " ")
	switch s.Status {
	case model.StatusFailed:
		return fmt.Sprintf("%s sync failed %s ago, %s: %s", name, f.age(s.LastAttempt), since, cause)
	case model.StatusPartial:
		return fmt.Sprintf("%s sync was partial %s ago, %s: %s", name, f.age(s.LastAttempt), since, cause)
	}
	if s.LastSuccess.IsZero() {
		return name + " has never synced"
	}
	return fmt.Sprintf("%s not synced since %s ago", name, f.age(s.LastSuccess))
}

// age renders how long before now t was, in its largest whole unit.
func (f *Freshness) age(t time.Time) string {
	d := f.now.Sub(t)
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dm", int(d/time.Minute))
}

// BackgroundWork reports whether a background Sync has anything to do: some
// cached Scope is Due, or a configured Source has no Scopes in the Cache yet
// (added after the first Sync).
func (f *Freshness) BackgroundWork() bool {
	cached := map[string]bool{}
	for _, k := range f.order {
		cached[k.Source] = true
		if f.ScopeDue(k) {
			return true
		}
	}
	for _, src := range f.cfg.Sources {
		if !cached[src.Name] {
			return true
		}
	}
	return false
}

// threshold is how old a Source's data may get before it is Stale. A Scope
// whose Source is no longer configured has no allowance.
func (f *Freshness) threshold(source string) time.Duration {
	for _, src := range f.cfg.Sources {
		if src.Name != source {
			continue
		}
		if src.StaleAfter.Set {
			return src.StaleAfter.Duration
		}
		return f.cfg.Settings.StaleAfter.Duration
	}
	return 0
}
