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
	NextPageToken string `json:"nextPageToken"`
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
	u := c.Endpoint + "/compute/v1/projects/" + url.PathEscape(project) + "/aggregated/instances"
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	tok, _ := c.Token(ctx)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return ScopeResult{Scope: project, Status: model.StatusFailed, Err: err.Error()}
	}
	defer resp.Body.Close()
	var page aggregatedList
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return ScopeResult{Scope: project, Status: model.StatusFailed, Err: err.Error()}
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
	return sr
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
