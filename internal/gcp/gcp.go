// Package gcp is the GCP Source adapter: it turns Compute Engine
// instances.aggregatedList results into Observations, one Scope per project.
package gcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Options mirrors the gcp [[source]] config.
type Options struct {
	Projects          []string
	EnvironmentLabels []string
	OSLabel           string
	QuotaProject      string
}

// Client reaches the Google APIs. Endpoint replaces both API hosts (tests and
// SSHF_GCP_ENDPOINT); Token supplies a bearer token from gcloud ADC.
type Client struct {
	HTTP     *http.Client
	Endpoint string
	Token    func(context.Context) (string, error)
	Backoff  int64 // base retry delay in nanoseconds; 0 means the default
}

// ScopeResult is one Scope's (one project's) outcome.
type ScopeResult struct {
	Scope        string
	Status       string // model.StatusOK, StatusPartial or StatusFailed
	Err          string
	Observations []model.Observation
	// UnreachableZones are zones the API could not answer for (partial
	// success); their previously cached Observations must be retained.
	UnreachableZones []string
}

// Result is the outcome of one Fetch.
type Result struct {
	Scopes []ScopeResult
}

// Fetch lists RUNNING instances of every project.
func Fetch(ctx context.Context, source string, opts Options, c *Client) Result {
	var res Result
	for _, p := range opts.Projects {
		res.Scopes = append(res.Scopes, fetchProject(ctx, source, p, opts, c))
	}
	return res
}

type aggregatedList struct {
	Items map[string]struct {
		Instances []instance `json:"instances"`
	} `json:"items"`
	NextPageToken string   `json:"nextPageToken"`
	Unreachables  []string `json:"unreachables"`
}

type instance struct {
	Name              string            `json:"name"`
	ID                string            `json:"id"`
	Status            string            `json:"status"`
	Zone              string            `json:"zone"`
	MachineType       string            `json:"machineType"`
	Labels            map[string]string `json:"labels"`
	NetworkInterfaces []struct {
		NetworkIP     string `json:"networkIP"`
		AccessConfigs []struct {
			NatIP string `json:"natIP"`
		} `json:"accessConfigs"`
	} `json:"networkInterfaces"`
}

func fetchProject(ctx context.Context, source, project string, opts Options, c *Client) ScopeResult {
	sr := ScopeResult{Scope: project, Status: model.StatusOK}
	failed := func(err error) ScopeResult {
		return ScopeResult{Scope: project, Status: model.StatusFailed, Err: err.Error()}
	}
	base := c.Endpoint + "/compute/v1/projects/" + url.PathEscape(project) + "/aggregated/instances"
	token := ""
	unreachable := map[string]bool{}
	finish := func() ScopeResult {
		if len(unreachable) > 0 {
			for z := range unreachable {
				sr.UnreachableZones = append(sr.UnreachableZones, z)
			}
			sort.Strings(sr.UnreachableZones)
			sr.Status = model.StatusPartial
			sr.Err = "zones unreachable: " + strings.Join(sr.UnreachableZones, ", ")
		}
		return sr
	}
	for {
		q := url.Values{}
		q.Set("filter", `status="RUNNING"`)
		q.Set("maxResults", "500")
		q.Set("returnPartialSuccess", "true")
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
				sr.Observations = append(sr.Observations, observe(source, project, in, opts))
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

// get performs one authenticated GET and decodes the JSON body into out.
func (c *Client) get(ctx context.Context, u, quotaProject string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	tok, err := c.Token(ctx)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if quotaProject != "" {
		req.Header.Set("X-Goog-User-Project", quotaProject)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(out)
}

func observe(source, project string, in instance, opts Options) model.Observation {
	o := model.Observation{
		Source: source, Scope: project, Name: in.Name,
		Attributes: map[string]string{
			"project":      project,
			"zone":         lastSegment(in.Zone),
			"status":       in.Status,
			"machine_type": lastSegment(in.MachineType),
			"instance_id":  in.ID,
			"domain":       fmt.Sprintf("c.%s.internal", project),
		},
	}
	for _, ni := range in.NetworkInterfaces {
		if ni.NetworkIP != "" {
			o.Addresses = append(o.Addresses, model.Address{Kind: model.KindInternal, Value: ni.NetworkIP})
		}
		for _, ac := range ni.AccessConfigs {
			if ac.NatIP != "" {
				o.Addresses = append(o.Addresses, model.Address{Kind: model.KindExternal, Value: ac.NatIP})
			}
		}
	}
	keys := make([]string, 0, len(in.Labels))
	for k := range in.Labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		o.Labels = append(o.Labels, k+"="+in.Labels[k])
	}
	for _, k := range opts.EnvironmentLabels {
		if v := in.Labels[k]; v != "" {
			o.Environment = v
			break
		}
	}
	if opts.OSLabel != "" {
		o.OS = in.Labels[opts.OSLabel]
	}
	return o
}

func lastSegment(s string) string {
	return s[strings.LastIndex(s, "/")+1:]
}
