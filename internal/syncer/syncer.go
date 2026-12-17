// Package syncer runs Source adapters and applies their results to the Cache.
package syncer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	stdsync "sync"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/jsonx"
	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Report summarizes one Source's sync.
type Report struct {
	Source string
	Scopes int
	Failed int
	Hosts  int
	// Excluded counts the Observations the Source's Exclusion dropped; Hosts
	// counts only those kept.
	Excluded int
	// Duration is the wall-clock time the Source's fetch took; its Scopes may
	// run concurrently, so it is not the sum of their Sync durations.
	Duration time.Duration
	Errors   []string // "<scope>: <message>" for each failed Scope
	// Warnings are "<scope>: <message>" for Scopes that synced ok with caveats.
	Warnings []string
}

// OK reports whether every Scope synced cleanly.
func (r Report) OK() bool { return r.Failed == 0 }

// AllFailed reports whether no Scope of the Source synced.
func (r Report) AllFailed() bool { return r.Scopes > 0 && r.Failed == r.Scopes }

// Line is the one-line summary printed by `hh sync`.
func (r Report) Line() string { return r.line(false) }

// TimedLine is Line with the Source's fetch duration after the counts.
func (r Report) TimedLine() string { return r.line(true) }

func (r Report) line(timed bool) string {
	state := "ok"
	switch {
	case r.AllFailed():
		state = "failed"
	case !r.OK():
		state = "partial"
	}
	excluded := ""
	if r.Excluded > 0 {
		excluded = fmt.Sprintf(", %d excluded", r.Excluded)
	}
	took := ""
	if timed {
		took = ", " + FormatDuration(r.Duration)
	}
	s := fmt.Sprintf("%s: %s (%d scopes, %d hosts%s%s)", r.Source, state, r.Scopes, r.Hosts, excluded, took)
	for _, e := range r.Errors {
		s += "\n  " + e
	}
	for _, w := range r.Warnings {
		s += "\n  warning: " + w
	}
	return s
}

// FormatDuration is how hh prints a runtime: it shows tenths of a second from one second up, whole
// milliseconds below, and "<1ms" under that.
func FormatDuration(d time.Duration) string {
	if d >= time.Second {
		return d.Round(100 * time.Millisecond).String()
	}
	if d < time.Millisecond {
		return "<1ms"
	}
	return d.Round(time.Millisecond).String()
}

// Sync pulls the given Sources (all when names is empty) into the Cache.
func Sync(cfg *config.Config, c *cache.Cache, names []string, now time.Time) ([]Report, error) {
	return sync(cfg, c, names, now, nil, nil)
}

// SyncProgress is Sync that also tells progress how many Scopes each Source
// will fetch and each Scope as it finishes. Calls to progress are serialized.
func SyncProgress(cfg *config.Config, c *cache.Cache, names []string, now time.Time, progress func(model.Progress)) ([]Report, error) {
	var mu stdsync.Mutex
	return sync(cfg, c, names, now, nil, func(p model.Progress) {
		mu.Lock()
		defer mu.Unlock()
		progress(p)
	})
}

// SyncDue is the background Sync: it syncs only Scopes that are Stale and
// not backed off after a recent failure (see Freshness.ScopeDue).
func SyncDue(cfg *config.Config, c *cache.Cache, now time.Time) ([]Report, error) {
	fresh, err := LoadFreshness(cfg, c, now)
	if err != nil {
		return nil, err
	}
	return sync(cfg, c, nil, now, fresh, nil)
}

// PruneRemoved drops the cached data of Sources no longer in the config.
func PruneRemoved(cfg *config.Config, c *cache.Cache) error {
	names := make([]string, 0, len(cfg.Sources))
	for _, src := range cfg.Sources {
		names = append(names, src.Name)
	}
	return c.PruneSources(names)
}

// fetched is one Source's adapter output, ready to apply to the Cache.
type fetched struct {
	model.Fetched
	// state, when non-empty, is recorded for the Source once its results are
	// in the Cache, and handed back to the adapter on the next Sync.
	state string
}

// sync pulls the named Sources; when fresh is non-nil, Scopes that are not Due
// are not fetched by the adapters (kept as they are in the Cache).
// Sources are fetched concurrently, since each fetch is network-bound, then
// applied to the Cache one at a time in config order.
func sync(cfg *config.Config, c *cache.Cache, names []string, now time.Time, fresh *Freshness, progress func(model.Progress)) ([]Report, error) {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var selected []config.Source
	order := map[string]int{}
	for i, src := range cfg.Sources {
		order[src.Name] = i
	}
	for _, src := range cfg.Sources {
		if len(want) == 0 || want[src.Name] {
			selected = append(selected, src)
		}
	}

	adapterFor := make([]adapter, len(selected))
	for i, src := range selected {
		a, ok := adapters[src.Type]
		if !ok {
			return nil, fmt.Errorf("source %q: unknown type %q", src.Name, src.Type)
		}
		adapterFor[i] = a
	}

	// Plan every fetch before starting any: this is the only part that reads
	// the Cache.
	var scopes []cache.ScopeStatus
	if fresh != nil {
		var err error
		if scopes, err = c.Scopes(); err != nil {
			return nil, err
		}
	}
	reqs := make([]request, len(selected))
	for i, src := range selected {
		state, err := c.SourceState(src.Name)
		if err != nil {
			return nil, err
		}
		reqs[i] = request{state: state, now: now, progress: progress}
		if fresh == nil {
			continue
		}
		name := src.Name
		reqs[i].background = true
		reqs[i].due = func(scope string) bool { return fresh.ScopeDue(model.ScopeKey{Source: name, Scope: scope}) }
		reqs[i].staleAfter = fresh.threshold(name)
		for _, s := range scopes {
			if s.Source == name {
				reqs[i].cached = append(reqs[i].cached, s)
			}
		}
	}

	fetches := make([]fetched, len(selected))
	took := make([]time.Duration, len(selected))
	var wg stdsync.WaitGroup
	for i, src := range selected {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f := &fetches[i]
			start := time.Now()
			*f = adapterFor[i].fetch(src, reqs[i])
			took[i] = time.Since(start)
		}()
	}
	wg.Wait()

	var reports []Report
	for i, src := range selected {
		f := fetches[i]
		rep := Report{Source: src.Name, Scopes: len(f.Results), Duration: took[i]}
		exclusion, err := compileExclusion(src)
		if err != nil {
			return nil, err
		}
		for _, res := range f.Results {
			var dropped int
			res.Observations, dropped = exclusion.apply(res.Observations)
			rep.Excluded += dropped
			// The Source type orders the tiles; the entry's position in the
			// config is Source order, which decides names and Addresses.
			for i := range res.Observations {
				res.Observations[i].SourceType = src.Type
				res.Observations[i].SourceOrder = order[src.Name]
			}
			if err := c.ApplyScope(src.Name, res, now); err != nil {
				return nil, err
			}
			rep.Hosts += len(res.Observations)
			if res.Status == model.StatusOK && res.Err != "" {
				rep.Warnings = append(rep.Warnings, res.Scope+": "+res.Err)
			}
			if res.Status == model.StatusOK {
				for _, w := range res.Warnings {
					rep.Warnings = append(rep.Warnings, res.Scope+": "+w)
				}
			}
			switch res.Status {
			case model.StatusFailed:
				rep.Failed++
				rep.Errors = append(rep.Errors, res.Scope+": "+res.Err)
			}
		}
		// Record the adapter's state only once its results are in the Cache.
		if f.state != "" {
			if err := c.SetSourceState(src.Name, f.state); err != nil {
				return nil, err
			}
		}
		// Remember what the Source's data now reflects, so a later edit to its
		// exclude_hosts, query or url makes its Scopes Stale. A Scope that
		// failed keeps the old fingerprint: its data may predate the edit. The
		// Cache files the fingerprint under the Source's Exclusion, the name
		// it had before query and url joined it; a new key would read every
		// Source as Stale once.
		// The first Sync of a Source, with nothing recorded yet, also records
		// when only some Scopes failed: no cached data predates the config, so
		// the Scopes that did sync are not Stale for it.
		record := rep.OK()
		if !record && rep.Failed < rep.Scopes {
			prior, err := c.SourceExclusion(src.Name)
			if err != nil {
				return nil, err
			}
			record = prior == ""
		}
		if record && rep.Scopes > 0 {
			if err := c.SetSourceExclusion(src.Name, fetchFingerprint(src)); err != nil {
				return nil, err
			}
		}
		// Scopes that no longer exist (a glob stopped matching) are dropped.
		if f.Authoritative {
			if err := c.PruneScopes(src.Name, f.Exists); err != nil {
				return nil, err
			}
		}
		if fresh != nil && rep.Scopes == 0 {
			continue
		}
		reports = append(reports, rep)
	}
	return reports, nil
}

// exclusion is a Source's compiled Exclusion.
type exclusion []*regexp.Regexp

// compileExclusion compiles src.ExcludeHosts as case-insensitive, unanchored
// regexes. Load already rejects a bad pattern; this covers a Config built
// without it.
func compileExclusion(src config.Source) (exclusion, error) {
	var ex exclusion
	for _, pat := range src.ExcludeHosts {
		re, err := regexp.Compile("(?i)" + pat)
		if err != nil {
			return nil, fmt.Errorf("source %q: exclude_hosts: bad regex %q: %w", src.Name, pat, err)
		}
		ex = append(ex, re)
	}
	return ex, nil
}

// apply returns the Observations whose name matches no pattern, and how many
// it dropped.
func (ex exclusion) apply(obs []model.Observation) (kept []model.Observation, dropped int) {
	if len(ex) == 0 {
		return obs, 0
	}
	for _, o := range obs {
		if ex.matches(o.Name) {
			dropped++
			continue
		}
		kept = append(kept, o)
	}
	return kept, dropped
}

func (ex exclusion) matches(name string) bool {
	for _, re := range ex {
		if re.MatchString(name) {
			return true
		}
	}
	return false
}

// fetchFingerprint identifies what a Sync of the Source fetches and keeps, and
// how it renders it: the Chef search query and chef_server_url, or relbase
// url and query, that narrow the fetch (the other Chef keys decide who asks,
// not what comes back), the Exclusion that drops Observations from it, and the
// Templates (host_name, keys and tile) and the Request fields (gcp). The
// Cache holds what the Templates rendered, so an edit to any of them must
// make the Scope Stale. A Source whose fingerprint has changed since its data
// was synced is Stale (see FetchChanges). The Exclusion list is a set, so
// order carries no meaning; key order and the order of the tile's lines do.
// Nothing configured gives "",
// which is also what a Source with no recorded fingerprint reads as. A
// fingerprint recorded by an older build never matches a Source's,
// which is deliberate: there is no back-compat, the Scope is refetched once.
func fetchFingerprint(src config.Source) string {
	v := struct {
		Exclude  []string `json:"exclude"`
		Query    string   `json:"query"`
		URL      string   `json:"url"`
		Chef     string   `json:"chef_server_url"`
		HostName string   `json:"host_name"`
		Keys     []string `json:"keys"`
		Tile     string   `json:"tile"`
		Fields   []string `json:"fields"`
		// The Software inventory's package globs (ADR 0016): a set, so sorted.
		InventoryPackages []string `json:"inventory_packages,omitempty"`
		// Chef's Request fields: paths, so a string path and the same path as an
		// array hash alike. Absent for the other types.
		ChefFields map[string][]string `json:"chef_fields,omitempty"`
	}{Query: src.Query, URL: src.URL, Chef: src.ChefServerURL, HostName: src.HostName}
	v.Exclude = append([]string{}, src.ExcludeHosts...)
	sort.Strings(v.Exclude)
	if src.Keys != nil {
		v.Keys = *src.Keys
	}
	if src.Tile != nil {
		v.Tile = *src.Tile
	}
	v.Fields = src.GCPFields()
	v.InventoryPackages = append([]string{}, src.InventoryPackages...)
	sort.Strings(v.InventoryPackages)
	v.ChefFields = src.ChefFields()
	if len(v.InventoryPackages) == 0 && len(v.Exclude) == 0 && v.Query == "" && v.URL == "" && v.Chef == "" && v.HostName == "" && len(v.Keys) == 0 && v.Tile == "" && len(v.Fields) == 0 && len(v.ChefFields) == 0 {
		return ""
	}
	b, _ := jsonx.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// FetchChanges names the configured Sources whose fetch fingerprint differs
// from the one their cached data was synced under: their exclude_hosts, query
// or url was edited since, so every Scope of theirs is Stale.
func FetchChanges(cfg *config.Config, c *cache.Cache) (map[string]bool, error) {
	changed := map[string]bool{}
	for _, src := range cfg.Sources {
		recorded, err := c.SourceExclusion(src.Name)
		if err != nil {
			return nil, err
		}
		if recorded != fetchFingerprint(src) {
			changed[src.Name] = true
		}
	}
	return changed, nil
}

// DroppedBy is the number of dropped Hosts one Scope's Observations were part of.
type DroppedBy struct {
	Source, Scope string
	Hosts         int
}

// Dropped is the Hosts left out of every listing because no Observation names
// them (ADR 0008), counted for the Sources of one Sync.
type Dropped struct {
	Hosts int
	By    []DroppedBy // by Source then Scope
}

// DroppedHosts finds the Hosts the Cache's Observations merge into that no
// Observation names, among those that involve a Scope of one of the Sources of
// reports. Sync reports them as one line, on every Sync.
func DroppedHosts(c *cache.Cache, reports []Report) (Dropped, error) {
	obs, err := c.Observations()
	if err != nil {
		return Dropped{}, err
	}
	synced := map[string]bool{}
	for _, r := range reports {
		synced[r.Source] = true
	}
	var d Dropped
	type key struct{ source, scope string }
	counts := map[key]int{}
	for _, members := range merge.Unnamed(obs) {
		scopes := map[key]bool{}
		for _, i := range members {
			if k := (key{obs[i].Source, obs[i].Scope}); synced[k.source] {
				scopes[k] = true
			}
		}
		if len(scopes) == 0 {
			continue
		}
		d.Hosts++
		for k := range scopes {
			counts[k]++
		}
	}
	for k, n := range counts {
		d.By = append(d.By, DroppedBy{k.source, k.scope, n})
	}
	sort.Slice(d.By, func(i, j int) bool {
		a, b := d.By[i], d.By[j]
		return a.Source < b.Source || a.Source == b.Source && a.Scope < b.Scope
	})
	return d, nil
}

// DroppedLine is the warning for dropped Hosts, naming the Source and Scope of
// each, or "" for none.
func DroppedLine(d Dropped) string {
	if d.Hosts == 0 {
		return ""
	}
	var from []string
	for _, b := range d.By {
		from = append(from, fmt.Sprintf("Source %s, Scope %s (%d)", b.Source, b.Scope, b.Hosts))
	}
	noun, verb := "hosts", "them"
	if d.Hosts == 1 {
		noun, verb = "host", "it"
	}
	return fmt.Sprintf("warning: %d %s dropped: no Observation names %s (check host_name): %s",
		d.Hosts, noun, verb, strings.Join(from, "; "))
}
