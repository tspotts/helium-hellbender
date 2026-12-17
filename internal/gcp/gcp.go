// Package gcp is the GCP Source adapter: it turns Compute Engine
// instances.aggregatedList results into Observations, one Scope per project.
package gcp

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/jsonx"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Options mirrors the gcp [[source]] config.
type Options struct {
	Projects      []string
	Folders       []string // folder IDs, enumerated recursively
	Organizations []string // organization IDs, enumerated recursively
	Include       []string // globs on project IDs; empty means all
	Exclude       []string // globs on project IDs, applied after Include
	Workers       int      // concurrent projects; 0 means defaultWorkers
	QuotaProject  string
	// InventoryPackages, when set, turns on the Software inventory: package-name
	// globs naming the packages kept from each instance's OS Config inventory
	// (ADR 0016).
	InventoryPackages []string
	// Due, when set, limits the fetch to Scopes it accepts; the others are
	// not fetched, but still count as existing. Project enumeration itself
	// runs unless SkipEnumeration is set: it is how the set of Scopes is known.
	Due model.ScopeFilter
	// SkipEnumeration replaces folder and organization enumeration with
	// KnownProjects (the Source's cached project Scopes). The result is then
	// not Authoritative and Enumerated is false.
	SkipEnumeration bool
	KnownProjects   []string
	// Engine renders each instance into an Observation from the Source's
	// Templates. Fields, when set, is the Request fields: what to ask the API
	// for in each instance.
	Engine *engine.Engine
	Fields []string
	// Progress, when set, hears how many Scopes will be fetched, then each as
	// it finishes. It is called from several goroutines.
	Progress func(model.Progress)
}

const (
	computeHost  = "https://compute.googleapis.com"
	crmHost      = "https://cloudresourcemanager.googleapis.com"
	osconfigHost = "https://osconfig.googleapis.com"
)

func (c *Client) osconfigBase() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	return osconfigHost
}

func (c *Client) computeBase() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	return computeHost
}

func (c *Client) crmBase() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	return crmHost
}

// Client reaches the Google APIs. Endpoint replaces both API hosts (tests and
// the hhtest build tag); Token supplies a bearer token from Application
// Default Credentials. Remint, when set, is told which token a 401 rejected
// and reports whether Token will now return a new one.
type Client struct {
	HTTP     *http.Client
	Endpoint string
	Token    func(context.Context) (string, error)
	Remint   func(rejected string) bool
	Backoff  time.Duration // base rate-limit retry delay; 0 means 1s
}

// Result is the outcome of one Fetch.
type Result struct {
	Scopes []model.ScopeResult // the Scopes fetched
	// Exists lists every Scope found, fetched or not.
	Exists []string
	// Authoritative is false when project enumeration failed or was skipped,
	// so Exists may be missing Scopes and callers must not prune the rest.
	Authoritative bool
	// Enumerated means every folder and organization was enumerated without
	// error, so the caller may record the time.
	Enumerated bool
}

const defaultWorkers = 8

// Fetch lists RUNNING instances of every project: the explicit projects plus
// those enumerated under folders and organizations, filtered by the
// include/exclude globs. Projects run in a bounded worker pool; the result
// has one Scope per project, sorted by project ID.
func Fetch(ctx context.Context, source string, opts Options, c *Client) Result {
	var res Result
	candidates := map[string]bool{}
	for _, p := range opts.Projects {
		candidates[p] = true
	}
	enumerated := len(parents(opts)) > 0 && !opts.SkipEnumeration
	res.Authoritative = !opts.SkipEnumeration
	if opts.SkipEnumeration {
		for _, p := range opts.KnownProjects {
			candidates[p] = true
		}
	}
	for _, parent := range parents(opts) {
		if opts.SkipEnumeration {
			break
		}
		start := time.Now()
		found, err := c.enumerate(ctx, parent, opts.QuotaProject)
		took := time.Since(start)
		for _, p := range found {
			candidates[p] = true
		}
		if err != nil {
			res.Authoritative = false
			enumerated = false
			res.Exists = append(res.Exists, parent)
			if opts.Due == nil || opts.Due(parent) {
				failed := model.ScopeResult{Scope: parent, Status: model.StatusFailed, Err: "enumerating projects: " + err.Error(), Duration: took}
				res.Scopes = append(res.Scopes, failed)
				report(opts, model.Progress{Source: source, Planned: 1})
				report(opts, model.Progress{Source: source, Scope: failed})
			}
		}
	}

	res.Enumerated = enumerated

	var projects []string
	for p := range candidates {
		if selected(p, opts) {
			projects = append(projects, p)
		}
	}
	sort.Strings(projects)

	workers := opts.Workers
	if workers <= 0 {
		workers = defaultWorkers
	}
	res.Exists = append(res.Exists, projects...)
	planned := 0
	for _, p := range projects {
		if opts.Due == nil || opts.Due(p) {
			planned++
		}
	}
	report(opts, model.Progress{Source: source, Planned: planned})
	results := make([]model.ScopeResult, len(projects))
	fetchedAt := make([]bool, len(projects))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, p := range projects {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if opts.Due != nil && !opts.Due(p) {
				return
			}
			fetchedAt[i] = true
			start := time.Now()
			results[i] = fetchProject(ctx, source, p, opts, c)
			results[i].Duration = time.Since(start)
			report(opts, model.Progress{Source: source, Scope: results[i]})
		}()
	}
	wg.Wait()
	for i, r := range results {
		if fetchedAt[i] {
			res.Scopes = append(res.Scopes, r)
		}
	}
	sort.SliceStable(res.Scopes, func(i, j int) bool { return res.Scopes[i].Scope < res.Scopes[j].Scope })
	sort.Strings(res.Exists)
	return res
}

func report(opts Options, p model.Progress) {
	if opts.Progress != nil {
		opts.Progress(p)
	}
}

func parents(opts Options) []string {
	var out []string
	for _, f := range opts.Folders {
		out = append(out, "folders/"+f)
	}
	for _, o := range opts.Organizations {
		out = append(out, "organizations/"+o)
	}
	return out
}

func selected(project string, opts Options) bool {
	match := func(globs []string) bool {
		for _, g := range globs {
			if ok, _ := path.Match(g, project); ok {
				return true
			}
		}
		return false
	}
	if len(opts.Include) > 0 && !match(opts.Include) {
		return false
	}
	return !match(opts.Exclude)
}

// enumerate returns the IDs of ACTIVE projects under parent ("folders/N" or
// "organizations/N"), descending into sub-folders. It returns what it found
// even when a later call fails.
func (c *Client) enumerate(ctx context.Context, parent, quotaProject string) ([]string, error) {
	var out []string
	var firstErr error
	queue := []string{parent}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		err := c.pages(ctx, "/v3/projects", cur, quotaProject, func(body []byte) error {
			var r struct {
				Projects []struct {
					ProjectID string `json:"projectId"`
					State     string `json:"state"`
				} `json:"projects"`
			}
			if err := json.Unmarshal(body, &r); err != nil {
				return err
			}
			for _, p := range r.Projects {
				if p.State == "" || p.State == "ACTIVE" {
					out = append(out, p.ProjectID)
				}
			}
			return nil
		})
		if err == nil {
			err = c.pages(ctx, "/v3/folders", cur, quotaProject, func(body []byte) error {
				var r struct {
					Folders []struct {
						Name string `json:"name"`
					} `json:"folders"`
				}
				if err := json.Unmarshal(body, &r); err != nil {
					return err
				}
				for _, f := range r.Folders {
					queue = append(queue, f.Name)
				}
				return nil
			})
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return out, firstErr
}

// pages walks a Resource Manager list endpoint for one parent.
func (c *Client) pages(ctx context.Context, endpointPath, parent, quotaProject string, each func([]byte) error) error {
	token := ""
	for {
		q := url.Values{}
		q.Set("parent", parent)
		q.Set("pageSize", "500")
		if token != "" {
			q.Set("pageToken", token)
		}
		var raw jsontext.Value
		if err := c.get(ctx, c.crmBase()+endpointPath+"?"+q.Encode(), quotaProject, &raw); err != nil {
			return err
		}
		if err := each(raw); err != nil {
			return err
		}
		var next struct {
			NextPageToken string `json:"nextPageToken"`
		}
		_ = json.Unmarshal(raw, &next)
		if next.NextPageToken == "" {
			return nil
		}
		token = next.NextPageToken
	}
}

// aggregatedList is one page of instances.aggregatedList. Each instance stays
// decoded JSON: the Source's Templates read it, and no field is hardcoded here.
type aggregatedList struct {
	Items map[string]struct {
		Instances []map[string]any `json:"instances"`
	} `json:"items"`
	NextPageToken string   `json:"nextPageToken"`
	Unreachables  []string `json:"unreachables"`
}

// pageFields is the fields parameter that asks for the Request fields of every
// instance, wrapped in the paging the fetch reads.
func pageFields(fields []string) string {
	if len(fields) == 0 {
		return ""
	}
	return "nextPageToken,unreachables,items/*/instances(" + strings.Join(fields, ",") + ")"
}

func fetchProject(ctx context.Context, source, project string, opts Options, c *Client) model.ScopeResult {
	sr := model.ScopeResult{Scope: project, Status: model.StatusOK}
	failed := func(err error) model.ScopeResult {
		return model.ScopeResult{Scope: project, Status: model.StatusFailed, Err: err.Error()}
	}
	base := c.computeBase() + "/compute/v1/projects/" + url.PathEscape(project) + "/aggregated/instances"
	token := ""
	unreachable := map[string]bool{}
	fields := opts.Fields
	if len(opts.InventoryPackages) > 0 {
		fields = WithJoinFields(fields)
	}
	type found struct {
		zone string
		in   map[string]any
	}
	cov := opts.Engine.NewCoverage()
	render := func(in map[string]any) error {
		o, err := cov.Render(in)
		if err != nil {
			name, _ := in["name"].(string)
			return fmt.Errorf("instance %s: %w", name, err)
		}
		o.Source, o.Scope, o.Project = source, project, project
		sr.Observations = append(sr.Observations, o)
		return nil
	}
	// Only a Source with a Software inventory holds the raw instances until the
	// last page, because the join needs their zones. Any other renders each page
	// at once and keeps just the Observations.
	var instances []found
	// finish runs once every page is read: a partial answer fails the Scope,
	// then the Software inventory is joined on, then each instance is rendered.
	finish := func() model.ScopeResult {
		if len(unreachable) > 0 {
			// A partial answer fails the whole Scope: the Observations of the
			// zones that did answer are not kept (spec #331, difference 4).
			zones := make([]string, 0, len(unreachable))
			for z := range unreachable {
				zones = append(zones, z)
			}
			sort.Strings(zones)
			return failed(fmt.Errorf("zones unreachable: %s", strings.Join(zones, ", ")))
		}
		var warnings []string
		if len(opts.InventoryPackages) > 0 {
			zoneSet := map[string]bool{}
			for _, f := range instances {
				zoneSet[f.zone] = true
			}
			zones := make([]string, 0, len(zoneSet))
			for z := range zoneSet {
				zones = append(zones, z)
			}
			sort.Strings(zones)
			byID := map[string]map[string]any{}
			for _, z := range zones {
				inv, err := c.softwareInventories(ctx, project, z, opts)
				if err != nil {
					if denied(err) {
						// ADR 0016: OS Config is off or not allowed for this
						// project. The Compute data is complete, so the Scope
						// still syncs, without Software rows.
						warnings = append(warnings, fmt.Sprintf("no Software inventory for project %s, zone %s: %s", project, z, osconfigDenial(err)))
						continue
					}
					return failed(fmt.Errorf("OS Config inventories in %s: %w", z, err))
				}
				for id, v := range inv {
					byID[id] = v
				}
			}
			for _, f := range instances {
				if id := f.in["id"]; id != nil {
					if v := byID[fmt.Sprint(id)]; v != nil {
						f.in["inventory"] = v
					}
				}
			}
		}
		for _, f := range instances {
			if err := render(f.in); err != nil {
				return failed(err)
			}
		}
		sr.Warnings = append(cov.Warnings(), warnings...)
		return sr
	}
	for {
		q := url.Values{}
		q.Set("filter", `status="RUNNING"`)
		q.Set("maxResults", "500")
		q.Set("returnPartialSuccess", "true")
		if f := pageFields(fields); f != "" {
			q.Set("fields", f)
		}
		if token != "" {
			q.Set("pageToken", token)
		}
		var page aggregatedList
		if err := c.get(ctx, base+"?"+q.Encode(), opts.QuotaProject, &page); err != nil {
			return failed(err)
		}
		zones := make([]string, 0, len(page.Items))
		for k := range page.Items {
			zones = append(zones, k)
		}
		sort.Strings(zones)
		for _, z := range zones {
			for _, in := range page.Items[z].Instances {
				if len(opts.InventoryPackages) == 0 {
					if err := render(in); err != nil {
						return failed(err)
					}
					continue
				}
				instances = append(instances, found{zone: lastSegment(z), in: in})
			}
		}
		for _, u := range page.Unreachables {
			unreachable[lastSegment(u)] = true
		}
		if page.NextPageToken == "" {
			return finish()
		}
		token = page.NextPageToken
	}
}

const maxAttempts = 5

// get performs one authenticated GET and decodes the JSON body into out.
// Rate-limit responses are retried with exponential backoff.
func (c *Client) get(ctx context.Context, u, quotaProject string, out any) error {
	delay := c.Backoff
	if delay == 0 {
		delay = time.Second
	}
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var rateLimited bool
		rateLimited, err = c.getOnce(ctx, u, quotaProject, out)
		if err == nil || !rateLimited {
			return err
		}
		if attempt == maxAttempts {
			break
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
		delay *= 2
	}
	return fmt.Errorf("rate limited by the API after %d attempts: %w", maxAttempts, err)
}

// getOnce sends one GET. A 401 asks Remint whether another token can be
// minted; if so the request is sent once more with it.
func (c *Client) getOnce(ctx context.Context, u, quotaProject string, out any) (rateLimited bool, err error) {
	tok, err := c.Token(ctx)
	if err != nil {
		return false, err
	}
	status, rateLimited, err := c.send(ctx, u, quotaProject, tok, out)
	if status != http.StatusUnauthorized || c.Remint == nil || !c.Remint(tok) {
		return rateLimited, err
	}
	if tok, err = c.Token(ctx); err != nil {
		return false, err
	}
	_, rateLimited, err = c.send(ctx, u, quotaProject, tok, out)
	return rateLimited, err
}

func (c *Client) send(ctx context.Context, u, quotaProject, tok string, out any) (status int, rateLimited bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, false, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if quotaProject != "" {
		req.Header.Set("X-Goog-User-Project", quotaProject)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, false, err
	}
	if resp.StatusCode == http.StatusOK {
		// Numbers keep the digits they were written with, for the Templates.
		return resp.StatusCode, false, jsonx.Unmarshal(body, out)
	}
	rateLimited, err = classify(resp.StatusCode, body)
	return resp.StatusCode, rateLimited, err
}

type apiError struct {
	Error struct {
		Message string `json:"message"`
		Errors  []struct {
			Reason string `json:"reason"`
		} `json:"errors"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

func (e apiError) hasReason(reasons ...string) bool {
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }
	var have []string
	for _, x := range e.Error.Errors {
		have = append(have, norm(x.Reason))
	}
	for _, x := range e.Error.Details {
		have = append(have, norm(x.Reason))
	}
	for _, r := range reasons {
		for _, h := range have {
			if h == norm(r) {
				return true
			}
		}
	}
	return false
}

// classify turns a non-200 response into an error. A 403 is inspected before
// being called "no access": it may be rate limiting or a disabled API.
func classify(status int, body []byte) (rateLimited bool, err error) {
	rateLimited, err = classifyBody(status, body)
	var ae apiError
	_ = json.Unmarshal(body, &ae)
	msg := ae.Error.Message
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	return rateLimited, &statusError{
		Status: status, RateLimited: rateLimited, err: err, Message: msg,
		APIDisabled: status == http.StatusForbidden && ae.hasReason("accessNotConfigured", "SERVICE_DISABLED"),
	}
}

// statusError is a non-200 answer. It keeps the HTTP status so a caller can
// tell a denial (403, 404) from every other failure; its text is the same.
type statusError struct {
	Status      int
	RateLimited bool
	// APIDisabled is a 403 that says the API is off for the project, and Message
	// is the API's own text. classifyBody's wording names Compute, so a caller of
	// another API words its own error from these.
	APIDisabled bool
	Message     string
	err         error
}

func (e *statusError) Error() string { return e.err.Error() }
func (e *statusError) Unwrap() error { return e.err }

func classifyBody(status int, body []byte) (rateLimited bool, err error) {
	var ae apiError
	_ = json.Unmarshal(body, &ae)
	msg := ae.Error.Message
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	switch {
	case status == http.StatusTooManyRequests,
		status == http.StatusForbidden && ae.hasReason("rateLimitExceeded", "userRateLimitExceeded", "RATE_LIMIT_EXCEEDED"):
		return true, fmt.Errorf("HTTP %d: %s", status, msg)
	case status == http.StatusForbidden && ae.hasReason("accessNotConfigured", "SERVICE_DISABLED"):
		return false, fmt.Errorf("Compute Engine API is disabled for the project (HTTP 403): %s", msg)
	case status == http.StatusForbidden:
		return false, fmt.Errorf("no access (HTTP 403): %s", msg)
	case status == http.StatusUnauthorized:
		return false, fmt.Errorf("credentials rejected (HTTP 401): %s; try `gcloud auth application-default login`", msg)
	}
	return false, fmt.Errorf("HTTP %d: %s", status, msg)
}

func lastSegment(s string) string {
	return s[strings.LastIndex(s, "/")+1:]
}
