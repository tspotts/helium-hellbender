// Package chef is the Chef Source adapter. It shells out to
// `knife search node` and reuses the user's existing knife configuration.
package chef

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Options configures one Chef Source.
type Options struct {
	Profile string // knife --profile
	Config  string // knife --config
	Knife   string // knife binary, default "knife"
	Query   string // search query, default "*:*"
	Timeout time.Duration
}

// ScopeResult is the Chef Scope's outcome (one Chef server per Source).
type ScopeResult struct {
	Scope        string
	Status       string
	Err          string
	Observations []model.Observation
}

// filter is the attribute list requested with knife's -f (partial search).
const filter = "name,fqdn,ipaddress,platform,chef_environment,run_list,tags"

// Fetch runs knife and turns every node into an Observation. The Scope is the
// Source name: one Source is one Chef server.
func Fetch(source string, opts Options) ScopeResult {
	res := ScopeResult{Scope: source, Status: model.StatusOK}
	obs, err := run(source, opts)
	if err != nil {
		res.Status, res.Err = model.StatusFailed, err.Error()
		return res
	}
	res.Observations = obs
	return res
}

func run(source string, opts Options) ([]model.Observation, error) {
	knife, query := opts.Knife, opts.Query
	if knife == "" {
		knife = "knife"
	}
	if query == "" {
		query = "*:*"
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	args := []string{"search", "node", query, "-F", "json", "-f", filter}
	if opts.Profile != "" {
		args = append(args, "--profile", opts.Profile)
	}
	if opts.Config != "" {
		args = append(args, "--config", opts.Config)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, knife, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("knife failed: %s", msg)
	}
	return parse(source, stdout.Bytes())
}

type node struct {
	Name        string   `json:"name"`
	FQDN        string   `json:"fqdn"`
	IPAddress   string   `json:"ipaddress"`
	Platform    string   `json:"platform"`
	Environment string   `json:"chef_environment"`
	RunList     []string `json:"run_list"`
	Tags        []string `json:"tags"`
}

type row struct {
	Data json.RawMessage `json:"data"`
}

func parse(source string, out []byte) ([]model.Observation, error) {
	var doc struct {
		Rows []json.RawMessage `json:"rows"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return nil, fmt.Errorf("parse knife output: %w", err)
	}
	var obs []model.Observation
	for i, raw := range doc.Rows {
		// Partial search wraps the attributes in "data"; accept a bare node too.
		var r row
		body := raw
		if json.Unmarshal(raw, &r) == nil && len(r.Data) > 0 {
			body = r.Data
		}
		var n node
		if err := json.Unmarshal(body, &n); err != nil {
			return nil, fmt.Errorf("parse knife row %d: %w", i, err)
		}
		if n.Name == "" && n.FQDN == "" {
			return nil, fmt.Errorf("knife row %d has no name", i)
		}
		obs = append(obs, observe(source, n))
	}
	return obs, nil
}

func observe(source string, n node) model.Observation {
	o := model.Observation{
		Source: source, Scope: source,
		Name:        n.Name,
		Environment: n.Environment,
		OS:          n.Platform,
		Attributes:  map[string]string{"chef.node_name": n.Name},
	}
	if n.FQDN != "" {
		o.Name = n.FQDN
	}
	if n.IPAddress != "" {
		o.Addresses = []model.Address{{Kind: model.KindInternal, Value: n.IPAddress}}
	}
	if n.FQDN == "" && n.IPAddress == "" {
		o.Attributes["chef.unaddressed"] = "true"
	}
	for _, t := range n.Tags {
		o.Labels = append(o.Labels, "chef-tag:"+t)
	}
	for _, item := range n.RunList {
		if strings.HasPrefix(item, "role[") && strings.HasSuffix(item, "]") {
			o.Labels = append(o.Labels, "chef-role:"+item[len("role["):len(item)-1])
		}
	}
	sort.Strings(o.Labels)
	return o
}
