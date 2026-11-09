// Command chefrecord sends signed partial-search requests to a Chef Server and
// writes the raw status, response headers and body of each probe to stdout. It
// is the recording spike's tool (spec #212, slice 3): run it by hand with
// `go run ./scripts/chefrecord`, never against a server you do not own. It is
// not part of hh.
//
// Credentials come from flags or CHEFRECORD_* environment variables only.
// Request headers (which carry the signature) and key material are never
// written.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/chef"
)

type probe struct {
	name  string
	q     string
	start int
}

var probes = []probe{
	{"first-page", "*:*", 0},
	{"second-page", "*:*", 1000},
	{"fuzzed-query", "tags:*a* OR roles:*a* OR fqdn:*a* OR addresses:*a* OR policy_name:*a* OR policy_group:*a*", 0},
	{"bad-query", "name:[", 0},
}

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("chefrecord", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("client-name", getenv("CHEFRECORD_CLIENT_NAME"), "Chef client name (env CHEFRECORD_CLIENT_NAME)")
	keyPath := fs.String("client-key", getenv("CHEFRECORD_CLIENT_KEY"), "path to the RSA client key (env CHEFRECORD_CLIENT_KEY)")
	server := fs.String("server-url", getenv("CHEFRECORD_SERVER_URL"), "https URL including /organizations/<org> (env CHEFRECORD_SERVER_URL)")
	caFile := fs.String("ssl-ca-file", getenv("CHEFRECORD_SSL_CA_FILE"), "extra CA bundle to trust (env CHEFRECORD_SSL_CA_FILE)")
	probeName := fs.String("probe", "", "run only this probe: "+probeNames())
	body := fs.String("body", "", "request body to send instead of the default eight-attribute body (raw bytes, not validated)")
	rows := fs.Int("rows", chef.PageSize, "rows per page")
	query := fs.String("query", "", "run one probe with this query instead of the fixed probes")
	apiVersion := fs.String("api-version", "", "X-Ops-Server-API-Version to send and sign (default 1; knife sends 2)")
	noUA := fs.Bool("no-user-agent", false, "send no User-Agent header (knife sends none)")
	count := fs.Bool("count", false, "page through the query (default *:*) and print total reported against rows fetched")
	byReceived := fs.Bool("by-received", false, "with -count, advance start by the rows received instead of by 1000 (compare the two walks)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	toRun := probes
	if *query != "" {
		toRun = []probe{{"custom", *query, 0}}
	}
	if *probeName != "" {
		toRun = nil
		for _, p := range probes {
			if p.name == *probeName {
				toRun = []probe{p}
			}
		}
		if toRun == nil {
			fmt.Fprintf(stderr, "chefrecord: unknown probe %q (probes: %s)\n", *probeName, probeNames())
			return 2
		}
	}

	var unset []string
	for _, c := range []struct{ flag, v string }{{"client-name", *name}, {"client-key", *keyPath}, {"server-url", *server}} {
		if c.v == "" {
			unset = append(unset, c.flag)
		}
	}
	if len(unset) > 0 {
		fmt.Fprintf(stderr, "chefrecord: unset: %s (set the flags or CHEFRECORD_* variables)\n", strings.Join(unset, ", "))
		return 2
	}
	if !strings.HasPrefix(*server, "https://") {
		fmt.Fprintln(stderr, "chefrecord: server-url must be https://")
		return 2
	}

	pemBytes, err := os.ReadFile(*keyPath)
	if err != nil {
		fmt.Fprintf(stderr, "chefrecord: cannot read client key %s\n", *keyPath)
		return 1
	}
	key, err := chef.ParsePrivateKey(pemBytes)
	if err != nil {
		fmt.Fprintf(stderr, "chefrecord: client key %s: %v\n", *keyPath, err)
		return 1
	}

	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if *caFile != "" {
		ca, err := os.ReadFile(*caFile)
		if err != nil || !pool.AppendCertsFromPEM(ca) {
			fmt.Fprintf(stderr, "chefrecord: cannot use ssl-ca-file %s\n", *caFile)
			return 1
		}
	}
	client := &http.Client{
		Timeout:   time.Minute,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}},
	}
	signer := chef.Signer{ClientName: *name, Key: key, APIVersion: *apiVersion}

	send := func(p probe) (*http.Response, error) {
		u := strings.TrimSuffix(*server, "/") + "/search/node?" + chef.SearchQuery(p.q, p.start, *rows)
		reqBody := defaultBody
		if *body != "" {
			reqBody = *body
		}
		req, err := http.NewRequest("POST", u, strings.NewReader(reqBody))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if err := signer.Sign(req); err != nil {
			return nil, err
		}
		if *noUA {
			req.Header.Set("User-Agent", "") // an empty value suppresses Go's default
		}
		return client.Do(req)
	}

	if *count {
		q := "*:*"
		if *query != "" {
			q = *query
		}
		w, err := countRows(send, q, *byReceived)
		if err != nil {
			fmt.Fprintf(stderr, "chefrecord: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "total = %d rows = %d distinct = %d requests = %d\n", w.total, w.rows, w.distinct, w.requests)
		return 0
	}

	code := 0
	for _, p := range toRun {
		fmt.Fprintf(stdout, "=== probe %s (q=%s start=%d) ===\n", p.name, p.q, p.start)
		resp, err := send(p)
		if err != nil {
			fmt.Fprintf(stdout, "error: %v\n\n", err)
			code = 1
			continue
		}
		raw, rerr := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Fprintf(stdout, "HTTP %d\n", resp.StatusCode)
		keys := make([]string, 0, len(resp.Header))
		for k := range resp.Header {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, v := range resp.Header[k] {
				fmt.Fprintf(stdout, "%s: %s\n", k, v)
			}
		}
		fmt.Fprintf(stdout, "\n%s\n", raw)
		if rerr != nil {
			fmt.Fprintf(stdout, "error reading body: %v\n", rerr)
			code = 1
		}
		fmt.Fprintln(stdout)
	}
	return code
}

func probeNames() string {
	var n []string
	for _, p := range probes {
		n = append(n, p.name)
	}
	return strings.Join(n, ", ")
}

// walk is what a paged search returned: the total the server reported, the rows
// it sent, how many distinct node names those were, and the requests it took.
type walk struct{ total, rows, distinct, requests int }

// maxRequests stops a -by-received walk that does not advance.
const maxRequests = 500

// countRows pages through q the way hh does (start += PageSize until start >=
// total), or with byReceived advances start by the rows each page held, and
// stops on an empty page.
func countRows(send func(probe) (*http.Response, error), q string, byReceived bool) (walk, error) {
	var w walk
	seen := map[string]bool{}
	for start := 0; w.requests < maxRequests; {
		resp, err := send(probe{"count", q, start})
		if err != nil {
			return walk{}, err
		}
		w.requests++
		raw, rerr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if rerr != nil {
			return walk{}, rerr
		}
		if resp.StatusCode != 200 {
			return walk{}, fmt.Errorf("HTTP %d at start=%d: %s", resp.StatusCode, start, raw)
		}
		var page struct {
			Total int `json:"total"`
			Rows  []struct {
				Data struct {
					Name string `json:"name"`
				} `json:"data"`
			} `json:"rows"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return walk{}, fmt.Errorf("start=%d: %w", start, err)
		}
		w.total = page.Total
		w.rows += len(page.Rows)
		for _, r := range page.Rows {
			seen[r.Data.Name] = true
		}
		w.distinct = len(seen)
		step := chef.PageSize
		if byReceived {
			step = len(page.Rows)
		}
		if step == 0 || start+step >= w.total {
			return w, nil
		}
		start += step
	}
	return w, fmt.Errorf("gave up after %d requests", maxRequests)
}

// defaultBody is the partial-search body sent when -body is not given: the eight
// attributes the Example config's Chef `fields` ask for.
var defaultBody = string(chef.SearchBody(map[string][]string{
	"name": {"name"}, "fqdn": {"fqdn"}, "ipaddress": {"ipaddress"}, "platform_version": {"platform_version"},
	"policy_name": {"policy_name"}, "policy_group": {"policy_group"}, "tags": {"tags"}, "roles": {"roles"},
}))
