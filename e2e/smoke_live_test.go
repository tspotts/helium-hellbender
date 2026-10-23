package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// smokeRun runs scripts/smoke-live.sh with fake knife, gcloud and curl first
// on PATH and the fake GCP server behind the curl shim and hh.
func smokeRun(t *testing.T, e *env, f *fakeGCP, extra ...string) (string, int) {
	t.Helper()
	skipUntilDemoServesChef(t)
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
	// UNVERIFIED: guessed shape (chefFixture rows served for every knife query)
	knifeOut := e.writeFile("knife-out.json", smokeKnifeFixture)
	e.writeConfig(`[[source]]
name = "chef"
type = "chef"

[[source]]
name = "gcp"
type = "gcp"
projects = ["proj-a"]
`)
	f.set("proj-a", 200, gcpItems("", map[string][]string{
		"us-c1-a": {gcpInstance("web-1", "us-c1-a", "10.0.0.1", "prod")},
	}))
	f.set("proj-off", 403, `{"error":{"code":403,"errors":[{"reason":"accessNotConfigured"}]}}`)

	cmd := exec.Command("bash", append([]string{script, binPath}, extra...)...)
	cmd.Env = append([]string{
		"HOME=" + e.root,
		"PATH=" + bin + ":" + os.Getenv("PATH"),
		"REAL_CURL=" + realCurl,
		"FAKE_KNIFE_OUT=" + knifeOut,
		"HH_GCP_ENDPOINT=" + f.srv.URL,
		"HH_CONFIG=" + e.config,
	}, e.extraEnv...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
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
	e.extraEnv = []string{
		"HH_LIVE=1",
		"HH_LIVE_GCP_PROJECT=proj-a",
		"HH_LIVE_GCP_DISABLED_PROJECT=proj-off",
		"HH_LIVE_GCP_FOLDER=123",
		"HH_LIVE_GCP_QUOTA_PROJECT=quota-p",
	}
	out, code := smokeRun(t, e, f)
	if code != 0 {
		t.Fatalf("smoke-live.sh exit = %d:\n%s", code, out)
	}
	for _, section := range []string{
		"== version", "== sync", "== sources", "== search (JSON)",
		"== gcp: ADC token via gcloud", "== gcp: aggregatedList shape",
		"== gcp: disabled-API 403 body", "== gcp: quota project",
		"== gcp: Resource Manager v3", "== gcp: hh sync against a scratch config",
		"== chef: raw knife partial-search JSON shape", "== chef: row count",
		"== chef: nodes with unset", "== chef: tags and run_list shapes",
		"== chef: hh view of Chef Hosts", "== done",
	} {
		contains(t, out, section)
	}
	notContains(t, out, "skipped")
	contains(t, out, "results = 4 rows = 4")
	contains(t, out, "web-1")
	if !strings.Contains(strings.Join(f.requests, "\n"), "Bearer fake-adc-token /compute/v1/projects/proj-off") {
		t.Errorf("curl sections did not reach the fake GCP server: %v", f.requests)
	}
}

func TestSmokeLiveRefusesWithoutOptIn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	out, code := smokeRun(t, e, newFakeGCP(t))
	if code != 2 {
		t.Fatalf("exit = %d, want 2:\n%s", code, out)
	}
	contains(t, out, "HH_LIVE=1 is not set")
}

func TestFakeKnifeRejectsBareFilterNames(t *testing.T) {
	t.Parallel()
	out, err := exec.Command("testdata/smokebin/knife", "search", "node", "*:*", "-F", "json", "-f", "name,fqdn").CombinedOutput()
	if err == nil {
		t.Fatalf("fake knife accepted bare -f names:\n%s", out)
	}
	contains(t, string(out), "not key=path")
}

// smokeKnifeFixture is the knife output the fake knife in smoke_live_test.go
// serves. Slice 7 (#219) replaces that shim with the fake Chef server and
// deletes this.
// UNVERIFIED: guessed shape (the knife-era row envelope)
const smokeKnifeFixture = `{"results":4,"rows":[
 {"url":"https://chef/nodes/web1","data":{"name":"web1","fqdn":"web1.prod.example.com","ipaddress":"10.1.2.3","platform_version":"22.04","platform":"ubuntu","chef_environment":"prod","run_list":["role[base]","recipe[nginx]","role[web]"],"tags":["frontend","canary"],"policy_name":"web","policy_group":"prod"}},
 {"url":"https://chef/nodes/bare","data":{"name":"bare-node","fqdn":null,"ipaddress":null,"platform":null,"chef_environment":"_default","run_list":[],"tags":[]}},
 {"url":"https://chef/nodes/nofields","data":{"name":"nofields","chef_environment":"lab"}},
 {"": {"name":"devdbfailover001a.us-central1-a.c.etsy-mysql-dev.internal","fqdn":null,"ipaddress":"10.248.0.112","platform":null,"chef_environment":"stable","run_list":["recipe[etsy_init::default]","recipe[hostgroup_devdbfailover::default]"],"tags":[],"policy_name":"devdbfailover","policy_group":"stable"}}
]}`
