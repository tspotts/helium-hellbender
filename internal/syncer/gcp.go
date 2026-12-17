package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"sort"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/jsonx"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// enumState is the GCP adapter's private state: when a Source's folders and
// organizations were last enumerated in full, in Unix milliseconds (whole
// seconds would age the timestamp by up to a second), and the discovery config
// in force then.
type enumState struct {
	AtMillis int64  `json:"enumerated_at_ms"`
	Config   string `json:"config"`
}

func encodeEnumState(at time.Time, config string) string {
	b, _ := json.Marshal(enumState{AtMillis: at.UnixMilli(), Config: config})
	return string(b)
}

// decodeEnumState reads recorded state; anything unreadable counts as never
// enumerated, which costs one extra enumeration.
func decodeEnumState(raw string) (at time.Time, config string) {
	var st enumState
	if json.Unmarshal([]byte(raw), &st) != nil || st.AtMillis == 0 {
		return time.Time{}, ""
	}
	return time.UnixMilli(st.AtMillis), st.Config
}

// fetchGCP lists a GCP Source. The result is not authoritative when project
// enumeration failed or was skipped. When every folder and organization was
// enumerated successfully, the result carries the state to record.
func fetchGCP(src config.Source, req request) fetched {
	e, err := engine.New(src.TemplateSpec())
	if err != nil {
		return fetched{Fetched: failedScope(src.Name, err, req.due)}
	}
	known, skip := skipEnumeration(req, src)
	res := gcp.Fetch(context.Background(), src.Name, gcp.Options{
		Projects: src.Projects, Folders: src.Folders, Organizations: src.Organizations,
		Include: src.Include, Exclude: src.Exclude, QuotaProject: src.QuotaProject,
		Workers: src.Workers, Engine: e, Fields: src.GCPFields(),
		InventoryPackages: src.InventoryPackages,
		Due:               req.due, SkipEnumeration: skip, KnownProjects: known, Progress: req.progress,
	}, gcp.NewClient())
	out := fetched{Fetched: model.Fetched{Results: res.Scopes, Exists: res.Exists, Authoritative: res.Authoritative}}
	if res.Enumerated {
		out.state = encodeEnumState(req.now, discoveryHash(src))
	}
	return out
}

// discoveryHash fingerprints the config that decides which projects
// enumeration finds: folders, organizations, include and exclude. Explicit
// projects are merged on every run, so they are left out. Each list is a set
// (order carries no meaning), so it is sorted first and reordering a list does
// not force an enumeration.
func discoveryHash(src config.Source) string {
	sorted := func(l []string) []string {
		l = append([]string{}, l...)
		sort.Strings(l)
		return l
	}
	b, _ := jsonx.Marshal([][]string{sorted(src.Folders), sorted(src.Organizations), sorted(src.Include), sorted(src.Exclude)})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// skipEnumeration reports whether a background Sync may reuse the cached
// project Scopes of a GCP Source instead of enumerating its folders and
// organizations, and returns those projects. It may when the last successful
// enumeration is younger than the Source's stale threshold, was made under the
// Source's current discovery config, and no cached project Scope has failed.
func skipEnumeration(req request, src config.Source) (known []string, skip bool) {
	if !req.background || len(src.Folders)+len(src.Organizations) == 0 {
		return nil, false
	}
	at, config := decodeEnumState(req.state)
	age := req.now.Sub(at) // negative after clock skew: enumerate
	if at.IsZero() || age < 0 || age >= req.staleAfter || config != discoveryHash(src) {
		return nil, false
	}
	for _, s := range req.cached {
		if strings.HasPrefix(s.Scope, "folders/") || strings.HasPrefix(s.Scope, "organizations/") {
			continue
		}
		if s.Status == model.StatusFailed {
			return nil, false
		}
		known = append(known, s.Scope)
	}
	return known, true
}
