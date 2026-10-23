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

	"github.com/tspotts/helium-hellbender/internal/model"
)

// DefaultTimeout is the one deadline over a whole Scope fetch (every page)
// when Options.Timeout is zero. It is not a config key.
const DefaultTimeout = 5 * time.Minute

// PageSize is the fixed number of rows requested per page; there is no config
// key for it.
const PageSize = 1000

// SearchBody is the partial-search body: always non-empty, because an empty
// {} returns full nodes. The attributes are the eight an Observation is built
// from.
const SearchBody = `{"name":["name"],"fqdn":["fqdn"],"ipaddress":["ipaddress"],"platform_version":["platform_version"],"policy_name":["policy_name"],"policy_group":["policy_group"],"tags":["tags"],"roles":["roles"]}`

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

func run(source string, opts Options) ([]model.Observation, error) {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	c := opts.Creds
	u, err := url.Parse(c.ServerURL)
	if err != nil {
		return nil, fmt.Errorf("chef_server_url is not a URL")
	}
	f := fetcher{
		creds:  c,
		host:   u.Host,
		query:  searchQuery(opts.Query),
		signer: Signer{ClientName: c.ClientName, Key: c.Key},
		client: &http.Client{
			Transport: &http.Transport{TLSClientConfig: c.TLSConfig(), Proxy: http.ProxyFromEnvironment},
			// A redirect would resend the request unsigned.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	defer f.client.CloseIdleConnections()

	var obs []model.Observation
	seen := map[string]bool{}
	row := 0
	for start, total := 0, 1; start < total; start += PageSize {
		pg, err := f.page(ctx, start)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				return nil, fmt.Errorf("timed out after %s", timeout)
			}
			return nil, err
		}
		total = pg.total // the server's latest word; it may change between pages
		for _, r := range pg.rows {
			n := r.node()
			if n.Name == "" && n.FQDN == "" {
				return nil, fmt.Errorf("chef row %d has no name", row)
			}
			row++
			key := n.Name
			if key == "" {
				key = n.FQDN
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			obs = append(obs, observe(source, n))
		}
	}
	return obs, nil
}

type fetcher struct {
	creds  Credentials
	host   string
	query  string
	signer Signer
	client *http.Client
}

type pageResult struct {
	total int
	rows  []searchRow
}

type searchRow struct {
	Data map[string]any `json:"data"`
}

// node reads the eight attributes. A non-string attribute and an "ERROR - ..."
// sentinel string (the server's way of saying the node lacks it) are absent. Tags
// and roles are lists of strings; anything else in them is dropped.
func (r searchRow) node() node {
	str := func(k string) string {
		s, ok := r.Data[k].(string)
		if !ok || strings.HasPrefix(s, "ERROR - ") {
			return ""
		}
		return s
	}
	strs := func(k string) []string {
		items, _ := r.Data[k].([]any)
		var out []string
		for _, it := range items {
			if s, ok := it.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return node{
		Tags: strs("tags"), Roles: strs("roles"),
		Name: str("name"), FQDN: str("fqdn"), IPAddress: str("ipaddress"),
		PlatformVersion: str("platform_version"), PolicyName: str("policy_name"), PolicyGroup: str("policy_group"),
	}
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
	target := f.creds.ServerURL + "/search/node?" + SearchQuery(f.query, start, PageSize)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader([]byte(SearchBody)))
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
		Total int         `json:"total"`
		Rows  []searchRow `json:"rows"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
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
		return fmt.Errorf("TLS verification failed: %v; set ssl_ca_file to trust the server's CA", cve.Err)
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("cannot reach Chef server %s: %v", f.host, err)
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
