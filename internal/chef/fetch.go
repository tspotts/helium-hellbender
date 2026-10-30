// Package chef is the Chef Source adapter. It queries the Chef Server's
// partial node search over HTTPS, signing each request itself (see Signer),
// and needs no third-party tool on PATH. The request body comes from the
// Source's `fields` and each answer row is turned into an Observation by the
// Source's Templates (the engine); this package knows no attribute names.
package chef

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// DefaultTimeout is the one deadline over a whole Scope fetch (every page)
// when Options.Timeout is zero. It is not a config key.
const DefaultTimeout = 5 * time.Minute

// PageSize is the fixed number of rows requested per page; there is no config
// key for it.
const PageSize = 1000

// missingAttribute is what the server answers for a path through a string or a
// number. With null it is the only way a result is missing.
const missingAttribute = "ERROR - Attribute does not exist"

// SearchBody is the partial-search body for fields, result names to paths. It
// is never empty (config load requires a field), because an empty {} returns
// whole nodes. Result names go out in sorted order.
func SearchBody(fields map[string][]string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(fields) //nolint:errcheck // a map of string slices always encodes
	return bytes.TrimSpace(b.Bytes())
}

// maxBody caps how much of one response is read.
const maxBody = 64 << 20

// Options configures one Chef Source that queries the Chef Server API
// in-process.
type Options struct {
	// Creds comes from ResolveCredentials. It carries key material: never
	// log or format it.
	Creds Credentials
	// Query is the search query: default "*:*", surrounding whitespace
	// trimmed; a query with no ":" is fuzzed (the rewrite knife applied, kept for
	// compatibility).
	Query string
	// Timeout bounds the whole Scope fetch, all pages; zero means
	// DefaultTimeout.
	Timeout time.Duration
	// Fields is the Source's `fields`: result names to paths into the merged
	// node (see config.Fields). It must not be empty.
	Fields map[string][]string
	// Engine renders each result row into an Observation.
	Engine *engine.Engine
	// Due, when set, is asked whether the Scope should be fetched; when it
	// says no, the Chef server is not contacted and nothing is fetched.
	Due model.ScopeFilter
}

// Fetch pages through the partial search and turns every node into an
// Observation. The Scope is the Source name: one Source is one Chef server,
// and the row set is authoritative. Any failed page fails the whole Scope.
func Fetch(source string, opts Options) model.Fetched {
	out := model.Fetched{Exists: []string{source}, Authoritative: true}
	if opts.Due != nil && !opts.Due(source) {
		return out
	}
	res := model.ScopeResult{Scope: source, Status: model.StatusOK}
	start := time.Now()
	cov := opts.Engine.NewCoverage()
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

// searchQuery trims the query and applies the fuzzing rewrite knife applied, kept for compatibility.
func searchQuery(q string) string {
	q = strings.TrimSpace(q)
	switch {
	case q == "":
		return "*:*"
	case strings.Contains(q, ":"):
		return q
	}
	var parts []string
	for _, f := range []string{"tags", "roles", "fqdn", "addresses", "policy_name", "policy_group"} {
		parts = append(parts, f+":*"+q+"*")
	}
	return strings.Join(parts, " OR ")
}

func run(source string, opts Options, cov *engine.Coverage) ([]model.Observation, error) {
	if len(opts.Fields) == 0 || opts.Engine == nil {
		return nil, errors.New("the Chef Source has no fields or Templates")
	}
	var obs []model.Observation
	seen := map[string]bool{}
	row := 0
	err := scan(opts, SearchBody(opts.Fields), PageSize, func(raw json.RawMessage) (bool, error) {
		row++
		r, err := decodeRow[searchRow](raw)
		if err != nil {
			return false, errors.New("cannot parse the Chef search response")
		}
		// A page can repeat a node when the result set shifts between pages.
		if r.URL != "" {
			if seen[r.URL] {
				return false, nil
			}
			seen[r.URL] = true
		}
		o, err := cov.Render(r.result())
		if err != nil {
			return false, fmt.Errorf("chef row %d: %w", row-1, err)
		}
		o.Source, o.Scope = source, source
		obs = append(obs, o)
		return false, nil
	})
	return obs, err
}

// FetchNodes is the fetch-only path `hh sample` takes: it asks for whole nodes
// (an empty partial-search body, which makes the server return every node
// whole, layers and all) instead of the Source's `fields`, and returns them
// decoded and unrendered. limit > 0 stops after that many nodes and asks for
// pages of that size; 0 reads every node. A search row that wraps the node as
// {"url":...,"data":{...}} is unwrapped.
func FetchNodes(opts Options, limit int) ([]map[string]any, error) {
	rows := PageSize
	if limit > 0 && limit < rows {
		rows = limit
	}
	var nodes []map[string]any
	err := scan(opts, []byte("{}"), rows, func(raw json.RawMessage) (bool, error) {
		n, err := decodeRow[map[string]any](raw)
		if err != nil {
			return false, errors.New("cannot parse the Chef search response")
		}
		if d, ok := n["data"].(map[string]any); ok {
			if _, isURL := n["url"].(string); isURL {
				n = d
			}
		}
		nodes = append(nodes, n)
		return limit > 0 && len(nodes) >= limit, nil
	})
	return nodes, err
}

// decodeRow decodes one search row, keeping numbers as written.
func decodeRow[T any](raw json.RawMessage) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	err := dec.Decode(&v)
	return v, err
}

// scan sends the search with body, rows at a time, and hands each answer row
// to each until it says stop or the rows run out. One deadline covers every
// page.
func scan(opts Options, body []byte, rows int, each func(json.RawMessage) (stop bool, err error)) error {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	c := opts.Creds
	u, err := url.Parse(c.ServerURL)
	if err != nil {
		return fmt.Errorf("chef_server_url is not a URL")
	}
	f := fetcher{
		creds:  c,
		host:   u.Host,
		query:  searchQuery(opts.Query),
		body:   body,
		rows:   rows,
		signer: Signer{ClientName: c.ClientName, Key: c.Key},
		client: &http.Client{
			Transport: &http.Transport{TLSClientConfig: c.TLSConfig(), Proxy: http.ProxyFromEnvironment},
			// A redirect would resend the request unsigned.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	defer f.client.CloseIdleConnections()

	for start, total := 0, 1; start < total; start += rows {
		pg, err := f.page(ctx, start)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				return fmt.Errorf("timed out after %s", timeout)
			}
			return err
		}
		total = pg.total // the server's latest word; it may change between pages
		for _, raw := range pg.rows {
			stop, err := each(raw)
			if err != nil {
				return err
			}
			if stop {
				return nil
			}
		}
	}
	return nil
}

type fetcher struct {
	creds  Credentials
	host   string
	query  string
	body   []byte
	rows   int // rows requested per page
	signer Signer
	client *http.Client
}

type pageResult struct {
	total int
	rows  []json.RawMessage
}

type searchRow struct {
	URL  string         `json:"url"`
	Data map[string]any `json:"data"`
}

// result is the row's data as the Templates see it: numbers keep their written
// digits, lists and hashes are whole, and a result the server could not find
// (the "ERROR - Attribute does not exist" string) is null like a missing one.
func (r searchRow) result() map[string]any {
	out := make(map[string]any, len(r.Data))
	for k, v := range r.Data {
		if s, ok := v.(string); ok && s == missingAttribute {
			v = nil
		}
		out[k] = v
	}
	return out
}

// SearchQuery is the raw query string of a node search. It is written the way
// knife writes it: `*` and `:` stay literal, because the Chef SaaS front end
// answers its own 404 to the percent-encoded form (q=%2A%3A%2A). Everything
// else outside the unreserved set is percent-encoded, a space as %20 (never
// `+`).
func SearchQuery(q string, start, rows int) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.WriteString("q=")
	for i := 0; i < len(q); i++ {
		c := q[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '-', c == '.', c == '_', c == '~', c == '*', c == ':':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	b.WriteString("&start=" + strconv.Itoa(start) + "&rows=" + strconv.Itoa(rows))
	return b.String()
}

// requestHost is the Host header value: always host:port, as knife sends it,
// even when the port is the https default.
func requestHost(u *url.URL) string {
	if u.Port() != "" {
		return u.Host
	}
	return net.JoinHostPort(u.Hostname(), "443")
}

// page requests one page. The request is signed afresh on every call.
func (f fetcher) page(ctx context.Context, start int) (pageResult, error) {
	target := f.creds.ServerURL + "/search/node?" + SearchQuery(f.query, start, f.rows)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(f.body))
	if err != nil {
		return pageResult{}, fmt.Errorf("chef_server_url is not a URL")
	}
	req.Header.Set("Content-Type", "application/json")
	if err := f.signer.Sign(req); err != nil {
		return pageResult{}, fmt.Errorf("cannot sign request")
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return pageResult{}, f.transportError(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return pageResult{}, f.transportError(err)
	}
	if resp.StatusCode != http.StatusOK {
		return pageResult{}, f.statusError(resp, body)
	}
	// Recorded shape: {"total":N,"start":N,"rows":[{"url":…,"data":{…}}]}.
	var doc struct {
		Total int               `json:"total"`
		Rows  []json.RawMessage `json:"rows"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber() // a 19-digit id must not become a float
	if err := dec.Decode(&doc); err != nil {
		return pageResult{}, errors.New("cannot parse the Chef search response")
	}
	return pageResult{total: doc.Total, rows: doc.Rows}, nil
}

// transportError describes a failure below HTTP. It never includes the
// request URL, which carries the query.
func (f fetcher) transportError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var cve *tls.CertificateVerificationError
	if errors.As(err, &cve) {
		return fmt.Errorf("TLS verification failed: %w; set ssl_ca_file to trust the server's CA", cve.Err)
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("cannot reach Chef server %s: %w", f.host, err)
}

// statusError turns a non-200 answer into the error line.
func (f fetcher) statusError(resp *http.Response, body []byte) error {
	// Recorded for 400 and 404 (not for 401, 403 or 5xx): {"error":["..."]}.
	var doc struct {
		Error []string `json:"error"`
	}
	msg := ""
	if json.Unmarshal(body, &doc) == nil && len(doc.Error) > 0 {
		msg = doc.Error[0]
	}
	status := resp.StatusCode
	switch {
	case status == 401 && strings.Contains(strings.ToLower(msg), "clock"):
		return errors.New("authentication failed: synchronise this host's clock")
	case status == 401:
		line := "authentication failed for client " + f.creds.ClientName
		if msg != "" {
			line += ": " + msg
		}
		return errors.New(line)
	case status == 403:
		return fmt.Errorf("not authorised for this organization on %s; check chef_server_url", f.host)
	case status == 404:
		if msg == "" {
			msg = "HTTP " + resp.Status
		}
		// The server's sentence ends in a period ("organization 'x' does not exist.").
		return fmt.Errorf("%s; check chef_server_url", strings.TrimSuffix(msg, "."))
	case status == 400:
		return fmt.Errorf("Chef rejected the query: %s", msg)
	case status >= 500:
		if msg != "" {
			return fmt.Errorf("Chef server error (%d): %s", status, msg)
		}
		return fmt.Errorf("Chef server error (%s)", resp.Status)
	}
	return fmt.Errorf("Chef server answered HTTP %s", resp.Status)
}
