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
	"encoding/json"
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

const body = `{"name":["name"],"fqdn":["fqdn"],"ipaddress":["ipaddress"],"platform_version":["platform_version"],"policy_name":["policy_name"],"policy_group":["policy_group"]}`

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
	query := fs.String("query", "", "run one probe with this query instead of the fixed probes")
	apiVersion := fs.String("api-version", "", "X-Ops-Server-API-Version to send and sign (default 1; knife sends 2)")
	noUA := fs.Bool("no-user-agent", false, "send no User-Agent header (knife sends none)")
	count := fs.Bool("count", false, "page through the query (default *:*) and print total reported against rows fetched")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	run1 := probes
	if *query != "" {
		run1 = []probe{{"custom", *query, 0}}
	}
	if *probeName != "" {
		run1 = nil
		for _, p := range probes {
			if p.name == *probeName {
				run1 = []probe{p}
			}
		}
		if run1 == nil {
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
		u := strings.TrimSuffix(*server, "/") + "/search/node?" + chef.SearchQuery(p.q, p.start, 1000)
		req, err := http.NewRequest("POST", u, strings.NewReader(body))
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
		total, rows, err := countRows(send, q)
		if err != nil {
			fmt.Fprintf(stderr, "chefrecord: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "total = %d rows = %d\n", total, rows)
		return 0
	}

	code := 0
	for _, p := range run1 {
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

// countRows pages through q the way hh does (start += 1000 until start >=
// total) and returns the total the server reported and the rows it sent.
func countRows(send func(probe) (*http.Response, error), q string) (total, rows int, err error) {
	for start := 0; ; start += 1000 {
		resp, err := send(probe{"count", q, start})
		if err != nil {
			return 0, 0, err
		}
		raw, rerr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if rerr != nil {
			return 0, 0, rerr
		}
		if resp.StatusCode != 200 {
			return 0, 0, fmt.Errorf("HTTP %d at start=%d: %s", resp.StatusCode, start, raw)
		}
		var page struct {
			Total int               `json:"total"`
			Rows  []json.RawMessage `json:"rows"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return 0, 0, fmt.Errorf("start=%d: %v", start, err)
		}
		total = page.Total
		rows += len(page.Rows)
		if start+1000 >= total {
			return total, rows, nil
		}
	}
}
