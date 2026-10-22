// Package chef is the Chef Source adapter. It shells out to
// `knife search node` or `knife node list` and reuses the user's existing
// knife configuration.
package chef

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Options configures one Chef Source.
type Options struct {
	Profile string // knife --profile
	Config  string // knife --config
	Knife   string // knife binary, default "knife"
	Query   string // search query, default "*:*"; Fetch only
	Timeout time.Duration
	// Due, when set, is asked whether the Scope should be fetched; when it
	// says no, knife is not run and nothing is fetched.
	Due model.ScopeFilter
}

// filter is the attribute list requested with knife's -f (partial search).
// knife requires key=path pairs; bare attribute names crash it.
const filter = "name=name,fqdn=fqdn,ipaddress=ipaddress,platform_version=platform_version,policy_name=policy_name,policy_group=policy_group"

// Fetch runs `knife search node` and turns every node into an Observation.
// The Scope is the Source name: one Source is one Chef server.
func Fetch(source string, opts Options) model.Fetched {
	return fetch(source, opts, search)
}

// FetchList runs `knife node list`, which reports node names only, so every
// Observation has a name and nothing else. Query is ignored.
func FetchList(source string, opts Options) model.Fetched {
	return fetch(source, opts, list)
}

func fetch(source string, opts Options, run func(string, Options) ([]model.Observation, error)) model.Fetched {
	out := model.Fetched{Exists: []string{source}, Authoritative: true}
	if opts.Due != nil && !opts.Due(source) {
		return out
	}
	res := model.ScopeResult{Scope: source, Status: model.StatusOK}
	start := time.Now()
	obs, err := run(source, opts)
	res.Duration = time.Since(start)
	if err != nil {
		res.Status, res.Err = model.StatusFailed, err.Error()
	} else {
		res.Observations = obs
	}
	out.Results = []model.ScopeResult{res}
	return out
}

func search(source string, opts Options) ([]model.Observation, error) {
	// Chef rejects a query with leading or trailing whitespace, which a TOML
	// multi-line string leaves behind.
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		query = "*:*"
	}
	out, err := runKnife(opts, "search", "node", query, "-F", "json", "-f", filter)
	if err != nil {
		return nil, err
	}
	return parse(source, out)
}

func list(source string, opts Options) ([]model.Observation, error) {
	out, err := runKnife(opts, "node", "list", "-F", "json")
	if err != nil {
		return nil, err
	}
	return parseList(source, out)
}

// runKnife runs knife with args plus the Profile and Config options and
// returns its stdout.
func runKnife(opts Options, args ...string) ([]byte, error) {
	knife := opts.Knife
	if knife == "" {
		knife = "knife"
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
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
	return stdout.Bytes(), nil
}

type node struct {
	Name            string `json:"name"`
	FQDN            string `json:"fqdn"`
	IPAddress       string `json:"ipaddress"`
	PlatformVersion string `json:"platform_version"`
	PolicyName      string `json:"policy_name"`
	PolicyGroup     string `json:"policy_group"`
}

// rowBody finds the node attributes in a knife row. Live knife wraps them
// under an empty-string key ({"": {...}}); also accept a "data" wrapper and a
// bare node.
func rowBody(raw json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	if d, ok := m["data"]; ok && len(d) > 0 && d[0] == '{' {
		return d
	}
	if _, ok := m["name"]; ok {
		return raw
	}
	if len(m) == 1 {
		for _, v := range m {
			if len(v) > 0 && v[0] == '{' {
				return v
			}
		}
	}
	return raw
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
		body := rowBody(raw)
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

// parseList reads `knife node list -F json`: an array of node names.
func parseList(source string, out []byte) ([]model.Observation, error) {
	var names []string
	if err := json.Unmarshal(out, &names); err != nil {
		return nil, fmt.Errorf("parse knife output: %w", err)
	}
	obs := make([]model.Observation, 0, len(names))
	for i, name := range names {
		if name == "" {
			return nil, fmt.Errorf("knife node %d has no name", i)
		}
		obs = append(obs, model.Observation{Source: source, Scope: source, Name: name})
	}
	return obs, nil
}

func observe(source string, n node) model.Observation {
	o := model.Observation{
		Source: source, Scope: source,
		Name:       n.Name,
		Attributes: map[string]string{},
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
	if n.PlatformVersion != "" {
		o.Attributes["chef.platform_version"] = n.PlatformVersion
	}
	if n.PolicyName != "" {
		o.Attributes["chef.policy_name"] = n.PolicyName
	}
	if n.PolicyGroup != "" {
		o.Attributes["chef.policy_group"] = n.PolicyGroup
	}
	return o
}
