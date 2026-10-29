// Package relbase is the Relbase Source adapter. Relbase is Etsy's registry of
// MySQL/Vitess database hosts; the adapter reads its /mysqld endpoint.
package relbase

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// DefaultTimeout bounds the whole GET, headers and body, when Options.Timeout
// is zero.
const DefaultTimeout = 30 * time.Second

// Options configures one Relbase Source.
type Options struct {
	URL string // the complete /mysqld endpoint
	// Query, when set, is a raw query string without a leading "?", appended
	// to URL with "?" so Relbase narrows the row set itself. Surrounding
	// whitespace is trimmed.
	Query   string
	Timeout time.Duration // zero means DefaultTimeout
	// Due, when set, is asked whether the Scope should be fetched; when it
	// says no, Relbase is not contacted and nothing is fetched.
	Due model.ScopeFilter
}

// Fetch reads the endpoint and renders every row into an Observation with the
// Templates in e; "." in a Template is one row of the answer's data. The Scope
// is the Source name: one Source is one Relbase server, and the row set is
// authoritative.
func Fetch(source string, opts Options, e *engine.Engine) model.Fetched {
	out := model.Fetched{Exists: []string{source}, Authoritative: true}
	if opts.Due != nil && !opts.Due(source) {
		return out
	}
	res := model.ScopeResult{Scope: source, Status: model.StatusOK}
	start := time.Now()
	cov := e.NewCoverage()
	obs, err := run(source, opts, cov)
	res.Duration = time.Since(start)
	if err != nil {
		res.Status, res.Err = model.StatusFailed, err.Error()
	} else {
		res.Observations = obs
		res.Warnings = cov.Warnings()
	}
	out.Results = []model.ScopeResult{res}
	return out
}

func run(source string, opts Options, e *engine.Coverage) ([]model.Observation, error) {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	// A TOML multi-line string carries surrounding whitespace; trim it, as
	// Chef's query is trimmed.
	target := opts.URL
	if q := strings.TrimSpace(opts.Query); q != "" {
		target += "?" + q
	}
	// No credentials: Relbase answers anonymous GETs.
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(target)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", target, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", target, err)
	}
	// A non-2xx answer fails the Scope whatever its body says: Relbase's
	// error pages are not /mysqld payloads.
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("GET %s: HTTP %s", target, resp.Status)
	}
	return parse(source, body, e)
}

func parse(source string, body []byte, e *engine.Coverage) ([]model.Observation, error) {
	var doc struct {
		Status string           `json:"status"`
		Data   []map[string]any `json:"data"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse relbase response: %w", err)
	}
	// Only a success answer is authoritative; anything else must not empty
	// the Scope.
	if doc.Status != "success" {
		return nil, fmt.Errorf("relbase answered status %q, want \"success\"", doc.Status)
	}
	var obs []model.Observation
	for i, r := range doc.Data {
		o, err := e.Render(r)
		if err != nil {
			return nil, fmt.Errorf("relbase row %d: %w", i, err)
		}
		o.Source, o.Scope = source, source
		obs = append(obs, o)
	}
	return obs, nil
}
