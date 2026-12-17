package syncer

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/inventory"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/relbase"
	"github.com/tspotts/helium-hellbender/internal/sample"
)

// SampleRequest says which Hosts `hh sample` wants.
type SampleRequest struct {
	Count int    // how many Hosts to keep; at least 1
	Host  string // when set, only the Host that host_name names this
	Scope string // when set, only this Scope is fetched
}

// SampledHost is one Host's response as the Source's transport decoded it,
// before any Template touched it. Name is what host_name renders for it, and
// is "" when it renders empty.
type SampledHost struct {
	Name string
	Data any
}

// SampleResult is the Hosts a live fetch found, and the Scopes that failed.
// A failed Scope does not stop the others.
type SampleResult struct {
	Hosts    []SampledHost
	Failures []string // "scope: error"
}

// Sample fetches src live and returns the decoded responses of the first
// req.Count Hosts, in name order, unrendered. It does not touch the Cache or
// Sync state. Chef is asked for whole nodes and gcp for whole instances (no
// Request fields), so the Sample shows every path a Template could use.
func Sample(src config.Source, req SampleRequest) (SampleResult, error) {
	a, ok := adapters[src.Type]
	if !ok {
		return SampleResult{}, fmt.Errorf("unknown source type %q", src.Type)
	}
	e, err := engine.New(src.TemplateSpec())
	if err != nil {
		return SampleResult{}, err
	}
	res, err := a.sample(src, req, e)
	if err != nil {
		return SampleResult{}, err
	}
	hosts := res.Hosts
	sort.SliceStable(hosts, func(i, j int) bool {
		a, b := hosts[i].Name, hosts[j].Name
		if (a == "") != (b == "") {
			return b == ""
		}
		return a < b
	})
	if req.Host != "" {
		var keep []SampledHost
		for _, h := range hosts {
			if strings.EqualFold(h.Name, req.Host) {
				keep = append(keep, h)
			}
		}
		hosts = keep
	}
	if req.Count > 0 && len(hosts) > req.Count {
		hosts = hosts[:req.Count]
	}
	res.Hosts = hosts
	return res, nil
}

// scopeDue is the Due filter for a --scope: every Scope when none is named.
func (r SampleRequest) scopeDue() model.ScopeFilter {
	if r.Scope == "" {
		return nil
	}
	return func(scope string) bool { return scope == r.Scope }
}

// captured turns what a capturing Engine kept into SampledHosts, and the
// failed Scopes of f into Failures.
func captured(c *engine.Capture, results []model.ScopeResult) SampleResult {
	var out SampleResult
	for _, h := range c.Hosts() {
		out.Hosts = append(out.Hosts, SampledHost{Name: h.Name, Data: h.Data})
	}
	for _, r := range results {
		if r.Status == model.StatusFailed {
			out.Failures = append(out.Failures, r.Scope+": "+r.Err)
		}
	}
	return out
}

func (gcpAdapter) sample(src config.Source, req SampleRequest, e *engine.Engine) (SampleResult, error) {
	ce, c := e.Capturing()
	// A Sample keeps every package, so `hh config check` can apply the globs.
	var allPackages []string
	if len(src.InventoryPackages) > 0 {
		allPackages = []string{gcp.AllPackages}
	}
	res := gcp.Fetch(context.Background(), src.Name, gcp.Options{
		Projects: src.Projects, Folders: src.Folders, Organizations: src.Organizations,
		Include: src.Include, Exclude: src.Exclude, QuotaProject: src.QuotaProject,
		Workers: src.Workers, Engine: ce, // no Fields: whole instances
		InventoryPackages: allPackages,
		Due:               req.scopeDue(),
	}, gcp.NewClient())
	return captured(c, res.Scopes), nil
}

func (relbaseAdapter) sample(src config.Source, req SampleRequest, e *engine.Engine) (SampleResult, error) {
	ce, c := e.Capturing()
	f := relbase.Fetch(src.Name, relbase.Options{URL: src.URL, Query: src.Query, Due: req.scopeDue()}, ce)
	return captured(c, f.Results), nil
}

func (inventoryAdapter) sample(src config.Source, req SampleRequest, e *engine.Engine) (SampleResult, error) {
	ce, c := e.Capturing()
	f := inventory.Fetch(src.Name, src.Paths, req.scopeDue(), ce)
	return captured(c, f.Results), nil
}

func (chefAdapter) sample(src config.Source, req SampleRequest, e *engine.Engine) (SampleResult, error) {
	if due := req.scopeDue(); due != nil && !due(src.Name) {
		return SampleResult{}, nil
	}
	creds, err := resolveChefCredentials(chef.CredentialsInput{
		ClientName: src.ClientName, ClientKey: src.ClientKey, ServerURL: src.ChefServerURL,
		Profile: src.Profile, SSLCAFile: src.SSLCAFile,
	}, chef.EnvFromOS())
	if err != nil {
		return SampleResult{}, err
	}
	// Naming a Host takes every node; otherwise the first few are enough.
	limit := req.Count
	if req.Host != "" {
		limit = 0
	}
	nodes, err := chef.FetchNodes(chef.Options{Creds: creds, Query: src.Query}, limit)
	if err != nil {
		return SampleResult{Failures: []string{src.Name + ": " + err.Error()}}, nil
	}
	var out SampleResult
	for _, n := range nodes {
		// The Templates name a Host from its fields, not from the whole node.
		name := e.HostName(chef.ApplyFields(chef.NodeView(n), src.ChefFields()))
		out.Hosts = append(out.Hosts, SampledHost{Name: name, Data: n})
	}
	return out, nil
}

// CheckView is one sampled Host's response as the Templates of src would see
// it after a Sync: Chef's whole node is cut down to the `fields` results, and
// a gcp instance to the Request fields.
func CheckView(src config.Source, data any) any {
	if a, ok := adapters[src.Type]; ok {
		return a.checkView(src, data)
	}
	return data
}

// PathView is the data a `fields` path of src addresses: for Chef the merged
// node, for the other Sources the response itself.
func PathView(src config.Source, data any) any {
	if a, ok := adapters[src.Type]; ok {
		return a.pathView(data)
	}
	return data
}

// PathStyle is the syntax src's `fields` paths are written in.
func PathStyle(src config.Source) sample.Style {
	if a, ok := adapters[src.Type]; ok {
		return a.pathStyle()
	}
	return sample.Dotted
}
