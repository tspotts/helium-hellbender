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
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	if err := fs.Parse(args); err != nil {
		return 2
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
	signer := chef.Signer{ClientName: *name, Key: key}

	code := 0
	for _, p := range probes {
		fmt.Fprintf(stdout, "=== probe %s (q=%s start=%d) ===\n", p.name, p.q, p.start)
		u := fmt.Sprintf("%s/search/node?q=%s&start=%d&rows=1000", strings.TrimSuffix(*server, "/"), url.QueryEscape(p.q), p.start)
		req, err := http.NewRequest("POST", u, strings.NewReader(body))
		if err != nil {
			fmt.Fprintf(stdout, "error: %v\n\n", err)
			code = 1
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		if err := signer.Sign(req); err != nil {
			fmt.Fprintf(stdout, "error: %v\n\n", err)
			code = 1
			continue
		}
		resp, err := client.Do(req)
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
