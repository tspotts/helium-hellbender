package e2e

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
)

// goEnv is the Go toolchain's own cache locations, so a child that runs `go`
// under a fake HOME still finds them.
func goEnv(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, k := range []string{"GOCACHE", "GOMODCACHE", "GOPATH", "GOFLAGS"} {
		b, err := exec.Command("go", "env", k).Output()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, k+"="+strings.TrimSpace(string(b)))
	}
	return out
}

func TestSmokeEtsyRefusesWithoutOptIn(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	ran := filepath.Join(bin, "make-ran")
	fake := "#!/bin/sh\ntouch '" + ran + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "make"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(repoRoot(t), "scripts/smoke-etsy.sh"))
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("smoke-etsy.sh ran without HH_LIVE=1:\n%s", out)
	}
	contains(t, string(out), "HH_LIVE=1")
	if _, err := os.Stat(ran); err == nil {
		t.Error("smoke-etsy.sh reached make without the opt-in")
	}
}

// smokeChefEnv is the credentials the smoke script's Chef section takes (the
// chefrecord variables) for the fake Chef Server f.
func smokeChefEnv(t *testing.T, f *chefFake) []string {
	t.Helper()
	key, err := filepath.Abs(chefKey)
	if err != nil {
		t.Fatal(err)
	}
	return []string{
		"CHEFRECORD_CLIENT_NAME=" + chefClient,
		"CHEFRECORD_CLIENT_KEY=" + key,
		"CHEFRECORD_SERVER_URL=" + f.URL + "/organizations/" + chefOrg,
		"CHEFRECORD_SSL_CA_FILE=" + f.ca,
	}
}

// smokeRun runs scripts/smoke-live.sh with a fake gcloud and a curl shim first
// on PATH, the fake GCP server behind the curl shim and hh, and the fake Chef
// Server f behind the Chef Source (nil f: no Chef credentials, no Chef Source).
func smokeRun(t *testing.T, e *env, f *fakeGCP, c *chefFake, extra ...string) (string, int) {
	t.Helper()
	realCurl, err := exec.LookPath("curl")
	if err != nil {
		t.Skip("curl not installed")
	}
	bin, err := filepath.Abs("testdata/smokebin")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../scripts/smoke-live.sh")
	if err != nil {
		t.Fatal(err)
	}
	cfg := exampleSource("gcp", "gcp", `projects = ["proj-a"]`+"\n")
	var chefEnv []string
	if c != nil {
		cfg = e.chefSource("") + "\n" + cfg
		chefEnv = smokeChefEnv(t, c)
	}
	e.writeConfig(cfg)
	f.set("proj-a", 200, gcpItems("", map[string][]string{
		"us-c1-a": {gcpRichInstance("proj-a", "web-1", "us-c1-a", "10.0.0.1")},
	}))
	f.set("proj-off", 403, `{"error":{"code":403,"errors":[{"reason":"accessNotConfigured"}]}}`)

	cmd := exec.Command("bash", append([]string{script, binPath}, extra...)...)
	cmd.Env = append([]string{
		"HOME=" + e.root,
		"PATH=" + bin + ":" + os.Getenv("PATH"),
		"REAL_CURL=" + realCurl,
		"HH_GCP_ENDPOINT=" + f.srv.URL,
		"GOOGLE_APPLICATION_CREDENTIALS=" + e.writeFile("adc.json", adcAuthorizedUser),
		"HH_CONFIG=" + e.config,
	}, goEnv(t)...)
	cmd.Env = append(append(cmd.Env, chefEnv...), e.extraEnv...)
	out, err := cmd.CombinedOutput()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func TestSmokeLiveRunsEverySectionAgainstFakes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	c := e.fakeChef(chefFixture()...)
	c.SetInject(func(n int, r *http.Request) *fakechef.Response {
		// The recorded bad-query 400 (e2e/testdata/chef/recorded/bad-query.http).
		if strings.Contains(r.URL.Query().Get("q"), "name:[") {
			return &fakechef.Response{Status: 400, Body: `{"error":["invalid search query: 'name:['"]}`}
		}
		return nil
	})
	e.extraEnv = []string{
		"HH_LIVE=1",
		"HH_LIVE_GCP_PROJECT=proj-a",
		"HH_LIVE_GCP_DISABLED_PROJECT=proj-off",
		"HH_LIVE_GCP_FOLDER=123",
		"HH_LIVE_GCP_QUOTA_PROJECT=quota-p",
		"HH_LIVE_INVENTORY=" + e.writeFile("check.ini", checkInventory),
	}
	out, code := smokeRun(t, e, f, c)
	if code != 0 {
		t.Fatalf("smoke-live.sh exit = %d:\n%s", code, out)
	}
	for _, section := range []string{
		"== version", "== sync", "== sources", "== search (JSON)",
		"== gcp: ADC token via gcloud", "== gcp: token endpoint responses", "== gcp: aggregatedList shape",
		"== gcp: disabled-API 403 body", "== gcp: quota project",
		"== gcp: Resource Manager v3", "== gcp: hh sync against a scratch config",
		"== chef: raw partial-search first page", "== chef: total reported vs rows fetched",
		"== chef: nodes with unset fqdn/ipaddress", "== chef: nodes with tags or roles", "== chef: malformed query",
		"== chef: hh sync and search of Chef Hosts",
		"== example config: hh sample", "== example config: hh config check", "== done",
	} {
		contains(t, out, section)
	}
	// hh config check ran on the Example's entry for each live type and
	// found nothing to report.
	for _, ok := range []string{"static: ok", "gcp: ok", "chef: ok"} {
		contains(t, out, ok)
	}
	notContains(t, out, "skipped")
	notContains(t, out, "knife")
	// The token step prints the response with the tokens removed and never
	// the secrets it read from the credentials file.
	contains(t, out, `"access_token_present": true`)
	contains(t, out, `"id_token_present": false`)
	notContains(t, out, "test-refresh-token")
	notContains(t, out, "test-client-secret")
	var good, bad int
	for _, tr := range f.tokens {
		switch tr.form.Get("refresh_token") {
		case "test-refresh-token":
			good++
		case "never-issued":
			bad++
		}
	}
	if bad != 1 || good < 2 { // the probe, and hh's own exchange (and its sync)
		t.Errorf("token requests: %d with the real refresh token, %d with a never-issued one: %+v", good, bad, f.tokens)
	}
	contains(t, out, "total = 4 rows = 4")
	contains(t, out, "HTTP 400")
	contains(t, out, "invalid search query: 'name:['")
	contains(t, out, "web1.prod.example.com")
	contains(t, out, "web-1")
	if !strings.Contains(strings.Join(f.requests, "\n"), "Bearer fake-adc-token /compute/v1/projects/proj-off") {
		t.Errorf("curl sections did not reach the fake GCP server: %v", f.requests)
	}

	// The probes and hh reached the fake Chef Server with signed partial
	// searches; the fake verifies every signature, so a 200 is a valid one.
	var probes, total int
	for _, r := range c.Requests() {
		if r.Method != "POST" || r.Path != "/organizations/"+chefOrg+"/search/node" {
			t.Errorf("unexpected Chef request %s %s", r.Method, r.Path)
		}
		if strings.Contains(r.RawQuery, "name:%5B") {
			probes++
		}
		if r.Status == 401 {
			t.Errorf("Chef request rejected: %s", r.RawQuery)
		}
		total++
	}
	if probes == 0 || total < 5 {
		t.Errorf("Chef requests = %d (bad-query probes %d), want the probes plus hh's own", total, probes)
	}
}

func TestSmokeLiveSkipsChefWithoutCredentials(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.extraEnv = []string{"HH_LIVE=1"}
	out, code := smokeRun(t, e, newFakeGCP(t), nil)
	if code != 0 {
		t.Fatalf("smoke-live.sh exit = %d:\n%s", code, out)
	}
	contains(t, out, "chef: skipped (set CHEFRECORD_CLIENT_NAME, CHEFRECORD_CLIENT_KEY and CHEFRECORD_SERVER_URL to enable)")
	notContains(t, out, "== chef: raw")
}

func TestSmokeLiveRefusesWithoutOptIn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	out, code := smokeRun(t, e, newFakeGCP(t), nil)
	if code != 2 {
		t.Fatalf("exit = %d, want 2:\n%s", code, out)
	}
	contains(t, out, "HH_LIVE=1 is not set")
}

// The scripts take the Example config's Templates from hh example-config; a
// literal copy of them would drift from it.
func TestScriptsCarryNoCopyOfTheExampleTemplates(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"../scripts/smoke-live.sh", "../scripts/demo/env.sh"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, lit := range []string{"host_name =", "tile =", "keys = ["} {
			if strings.Contains(string(b), lit) {
				t.Errorf("%s has a literal copy of Example Templates (%q)", p, lit)
			}
		}
	}
}
