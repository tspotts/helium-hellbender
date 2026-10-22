// Package relbase is the Relbase Source adapter. Relbase is Etsy's registry of
// MySQL/Vitess database hosts; the adapter reads its /mysqld endpoint.
package relbase

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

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

// Fetch reads the endpoint and turns every row into an Observation. The Scope
// is the Source name: one Source is one Relbase server, and the row set is
// authoritative.
func Fetch(source string, opts Options) model.Fetched {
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

func run(source string, opts Options) ([]model.Observation, error) {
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
	return parse(source, body)
}

// row is the part of a /mysqld row that becomes an Observation. Monitoring
// counters, read-only flags, freshness dates and the rest are not decoded.
type row struct {
	Host              string            `json:"host"`
	Enabled           bool              `json:"enabled"`
	Side              string            `json:"side"`
	MySQLRole         string            `json:"mysql_role"`
	DBClass           string            `json:"db_class"`
	Dataset           string            `json:"dataset"`
	Zone              string            `json:"zone"`
	IsVitessNative    bool              `json:"is_vitess_native"`
	VitessTabletTypes string            `json:"vitess_tablet_types"`
	DBNumber          int               `json:"db_number"`
	Port              int               `json:"port"`
	DBs               map[string]string `json:"dbs"`
	Vitess            map[string]tablet `json:"vitess"`
}

type tablet struct {
	KeyRange   string `json:"vt_keyrange"`
	TabletType string `json:"tablet_type"`
}

func parse(source string, body []byte) ([]model.Observation, error) {
	var doc struct {
		Status string `json:"status"`
		Data   []row  `json:"data"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("parse relbase response: %w", err)
	}
	// Only a success answer is authoritative; anything else must not empty
	// the Scope.
	if doc.Status != "success" {
		return nil, fmt.Errorf("relbase answered status %q, want \"success\"", doc.Status)
	}
	var obs []model.Observation
	for i, r := range doc.Data {
		if r.Host == "" {
			return nil, fmt.Errorf("relbase row %d has no host", i)
		}
		obs = append(obs, observe(source, r))
	}
	return obs, nil
}

func observe(source string, r row) model.Observation {
	o := model.Observation{
		Source: source, Scope: source,
		Name:      r.Host,
		Addresses: []model.Address{{Kind: model.KindName, Value: r.Host}},
		Attributes: map[string]string{
			"enabled":          strconv.FormatBool(r.Enabled),
			"is_vitess_native": strconv.FormatBool(r.IsVitessNative),
			"db_number":        strconv.Itoa(r.DBNumber),
			"port":             strconv.Itoa(r.Port),
		},
	}
	for k, v := range map[string]string{
		"side": r.Side, "mysql_role": r.MySQLRole, "db_class": r.DBClass, "dataset": r.Dataset,
		"zone": r.Zone, "vitess_tablet_types": r.VitessTabletTypes,
	} {
		if v != "" {
			o.Attributes[k] = v
		}
	}
	labels := map[string]bool{}
	for db := range r.DBs {
		labels[model.Label("db", db)] = true
	}
	for _, t := range r.Vitess {
		labels[model.Label("keyrange", t.KeyRange)] = true
		labels[model.Label("tablet_type", t.TabletType)] = true
	}
	for l := range labels {
		o.Labels = append(o.Labels, l)
	}
	sort.Strings(o.Labels)
	return o
}
