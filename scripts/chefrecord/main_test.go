package main

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
)

const keyDir = "../../e2e/testdata/chef"

func noEnv(string) string { return "" }

func fixture(t *testing.T) (*fakechef.Server, []string) {
	t.Helper()
	keyPEM, err := os.ReadFile(filepath.Join(keyDir, "test_client.pem"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := chef.ParsePrivateKey(keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	srv := fakechef.New(t, fakechef.Config{Org: "acme", ClientName: "tester", PublicKey: &key.PublicKey})
	var nodes []map[string]any
	for i := 0; i < 1500; i++ {
		nodes = append(nodes, map[string]any{"name": fmt.Sprintf("node%04d", i), "fqdn": fmt.Sprintf("node%04d.example.test", i)})
	}
	srv.SetNodes(nodes)
	srv.SetInject(func(n int, r *http.Request) *fakechef.Response {
		// The recorded bad-query 400 (e2e/testdata/chef/recorded/bad-query.http).
		if strings.Contains(r.URL.Query().Get("q"), "[") {
			return &fakechef.Response{Status: 400, Body: `{"error":["invalid search query: 'name:['"]}`}
		}
		return nil
	})
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, srv.CertPEM(), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{
		"-client-name", "tester",
		"-client-key", filepath.Join(keyDir, "test_client.pem"),
		"-server-url", srv.URL + "/organizations/acme",
		"-ssl-ca-file", caFile,
	}
	return srv, args
}

func TestRecordsRawResponsePerProbe(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(args, noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}

	// What we send: signed partial-search POSTs, six-attribute body.
	reqs := srv.Requests()
	if len(reqs) < 3 {
		t.Fatalf("want at least 3 probes, got %d", len(reqs))
	}
	first := reqs[0]
	if first.Method != "POST" || first.Path != "/organizations/acme/search/node" {
		t.Errorf("first request = %s %s", first.Method, first.Path)
	}
	if !strings.Contains(first.RawQuery, "rows=1000") || !strings.Contains(first.RawQuery, "start=0") {
		t.Errorf("first query = %q", first.RawQuery)
	}
	wantBody := `{"name":["name"],"fqdn":["fqdn"],"ipaddress":["ipaddress"],"platform_version":["platform_version"],"policy_name":["policy_name"],"policy_group":["policy_group"],"tags":["tags"],"roles":["roles"]}`
	if string(first.Body) != wantBody {
		t.Errorf("body = %s", first.Body)
	}
	if first.Status != 200 {
		t.Errorf("first status = %d (signature rejected?)", first.Status)
	}
	var sawBad, sawPage2 bool
	for _, r := range reqs {
		sawBad = sawBad || r.Status == 400
		sawPage2 = sawPage2 || strings.Contains(r.RawQuery, "start=1000")
	}
	if !sawBad {
		t.Error("no deliberately bad query probe answered 400")
	}
	if !sawPage2 {
		t.Error("no second-page probe (start=1000)")
	}

	// What we write: status, headers and raw body per probe.
	o := out.String()
	for _, want := range []string{"HTTP 200", "HTTP 400", "Content-Type: application/json", `"total":1500`, `{"error":["invalid search query: 'name:['"]}`, "node0000.example.test"} {
		if !strings.Contains(o, want) {
			t.Errorf("output missing %q", want)
		}
	}
	if n := strings.Count(o, "=== probe "); n != len(reqs) {
		t.Errorf("%d probe sections for %d requests", n, len(reqs))
	}
}

func TestOutputNeverHoldsKeyMaterialOrSignature(t *testing.T) {
	_, args := fixture(t)
	var out, errb bytes.Buffer
	run(args, noEnv, &out, &errb)
	pemBytes, _ := os.ReadFile(filepath.Join(keyDir, "test_client.pem"))
	blk, _ := pem.Decode(pemBytes)
	k, _ := x509.ParsePKCS1PrivateKey(blk.Bytes)
	all := out.String() + errb.String()
	for _, bad := range []string{"PRIVATE KEY", "X-Ops-Authorization", k.D.String(), "test_client.pem"} {
		if strings.Contains(all, bad) {
			t.Errorf("output contains %q", bad)
		}
	}
}

func TestCredentialsFromEnv(t *testing.T) {
	srv, args := fixture(t)
	env := map[string]string{
		"CHEFRECORD_CLIENT_NAME": args[1],
		"CHEFRECORD_CLIENT_KEY":  args[3],
		"CHEFRECORD_SERVER_URL":  args[5],
		"CHEFRECORD_SSL_CA_FILE": args[7],
	}
	var out, errb bytes.Buffer
	if code := run(nil, func(k string) string { return env[k] }, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if len(srv.Requests()) == 0 {
		t.Error("no requests sent")
	}
}

func TestMissingCredentialsListsUnset(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"-client-name", "x"}, noEnv, &out, &errb)
	if code == 0 {
		t.Fatal("want failure")
	}
	for _, want := range []string{"client-key", "server-url"} {
		if !strings.Contains(errb.String(), want) {
			t.Errorf("stderr %q does not name %s", errb.String(), want)
		}
	}
}

func TestRefusesPlainHTTP(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"-client-name", "x", "-client-key", "k", "-server-url", "http://x/organizations/o"}, noEnv, &out, &errb)
	if code == 0 || !strings.Contains(errb.String(), "https") {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
}
