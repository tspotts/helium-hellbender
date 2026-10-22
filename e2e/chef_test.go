package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The last row is a recording of `knife search node ... -f <filter> -F json`
// from the live Chef server (2026-10-20): fqdn/platform null, policyfile node.
const chefFixture = `{"results":4,"rows":[
 {"url":"https://chef/nodes/web1","data":{"name":"web1","fqdn":"web1.prod.example.com","ipaddress":"10.1.2.3","platform_version":"22.04","platform":"ubuntu","chef_environment":"prod","run_list":["role[base]","recipe[nginx]","role[web]"],"tags":["frontend","canary"],"policy_name":"web","policy_group":"prod"}},
 {"url":"https://chef/nodes/bare","data":{"name":"bare-node","fqdn":null,"ipaddress":null,"platform":null,"chef_environment":"_default","run_list":[],"tags":[]}},
 {"url":"https://chef/nodes/nofields","data":{"name":"nofields","chef_environment":"lab"}},
 {"": {"name":"devdbfailover001a.us-central1-a.c.etsy-mysql-dev.internal","fqdn":null,"ipaddress":"10.248.0.112","platform":null,"chef_environment":"stable","run_list":["recipe[etsy_init::default]","recipe[hostgroup_devdbfailover::default]"],"tags":[],"policy_name":"devdbfailover","policy_group":"stable"}}
]}`

// fakeKnife installs a knife on PATH that records its argv and prints out.
// With code != 0 it writes an error to stderr and exits with code instead.
// Returns the path of the argv log (one argument per line).
func (e *env) fakeKnife(out string, code int) string {
	e.t.Helper()
	dir := filepath.Join(e.root, "bin")
	os.MkdirAll(dir, 0o755)
	fixture := e.writeFile("knife-out.json", out)
	argv := filepath.Join(e.root, "knife-argv")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$@\" > %q\nif [ %d -ne 0 ]; then echo 'ERROR: 401 Unauthorized' >&2; exit %d; fi\ncat %q\n", argv, code, code, fixture)
	if err := os.WriteFile(filepath.Join(dir, "knife"), []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
	// Per-child PATH, not t.Setenv: that would forbid t.Parallel.
	e.extraEnv = append(e.extraEnv, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argv
}

func (e *env) chefConfig(extra string) {
	e.writeConfig("[[source]]\nname = \"chef\"\ntype = \"chef_search\"\n" + extra)
}

type jsonHost struct {
	Name      string `json:"name"`
	Aliases   []string
	Addresses []struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	} `json:"addresses"`
	Labels  []string `json:"labels"`
	Sources []struct {
		SourceType string            `json:"source_type"`
		Attributes map[string]string `json:"attributes"`
	} `json:"sources"`
}

// attr is the Attribute k of the Host's first Source.
func (h jsonHost) attr(k string) string { return h.Sources[0].Attributes[k] }

func (e *env) searchJSON(q string) []jsonHost {
	e.t.Helper()
	r := e.runC("search", "--json", q)
	if r.code != 0 {
		e.t.Fatalf("search: %+v", r)
	}
	var hs []jsonHost
	if err := json.Unmarshal([]byte(r.stdout), &hs); err != nil {
		e.t.Fatalf("%v\n%s", err, r.stdout)
	}
	return hs
}

func TestChefSourceCapturesNodeFields(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	argv := e.fakeKnife(chefFixture, 0)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("web1")
	if len(hs) != 1 {
		t.Fatalf("hosts = %+v", hs)
	}
	h := hs[0]
	if h.Name != "web1.prod.example.com" {
		t.Errorf("host = %+v", h)
	}
	if len(h.Addresses) != 1 || h.Addresses[0].Value != "10.1.2.3" {
		t.Errorf("addresses = %+v", h.Addresses)
	}
	if len(h.Labels) != 0 {
		t.Errorf("labels = %v, want none: Chef nodes carry no tags or roles", h.Labels)
	}
	if h.attr("chef.platform_version") != "22.04" || h.attr("chef.policy_name") != "web" || h.attr("chef.policy_group") != "prod" {
		t.Errorf("attributes = %+v", h.Sources[0].Attributes)
	}
	b, _ := os.ReadFile(argv)
	args := strings.Fields(string(b))
	if len(args) < 5 || strings.Join(args[:5], " ") != "search node *:* -F json" {
		t.Errorf("argv = %q", args)
	}
	if !strings.Contains("\n"+string(b), "\n-f\n") {
		t.Errorf("argv lacks -f filter: %q", args)
	}
	for _, want := range []string{"platform_version=platform_version", "policy_name=policy_name", "policy_group=policy_group"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("-f filter lacks %q", want)
		}
	}
	// knife crashes on bare attribute names: every -f entry must be key=path.
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for i, l := range lines {
		if l == "-f" && i+1 < len(lines) {
			for _, part := range strings.Split(lines[i+1], ",") {
				if !strings.Contains(part, "=") {
					t.Errorf("-f entry %q is not key=path", part)
				}
			}
		}
	}
}

// Live knife wraps each partial-search row under an empty-string key and
// returns null for fqdn/platform on nodes that never reported them.
func TestChefSourceParsesLiveKnifeRowShape(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(`{"results":2,"rows":[
 {"":{"name":"async-worker-red-xftf.us-central1-c.c.etsy-async-compute-prod.internal","fqdn":null,"ipaddress":"10.249.192.37","platform":null,"chef_environment":"stable","run_list":["recipe[etsy_init::default]"],"tags":[]}},
 {"":{"name":"ubuntu-builder.c.etsy-jenkins-try-prod.internal","fqdn":null,"ipaddress":null,"platform":null,"chef_environment":"stable","run_list":[],"tags":[]}}
]}`, 0)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("async-worker")
	if len(hs) != 1 || hs[0].Name != "async-worker-red-xftf.us-central1-c.c.etsy-async-compute-prod.internal" {
		t.Fatalf("hosts = %+v", hs)
	}
	if len(hs[0].Addresses) != 1 || hs[0].Addresses[0].Value != "10.249.192.37" {
		t.Errorf("addresses = %+v", hs[0].Addresses)
	}
	if len(e.searchJSON("ubuntu-builder")) != 1 {
		t.Error("unaddressed node dropped")
	}
}

func TestChefNodeWithoutFqdnOrIPIsKeptUnaddressed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefFixture, 0)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, name := range []string{"bare-node", "nofields"} {
		hs := e.searchJSON(name)
		if len(hs) != 1 {
			t.Fatalf("%s: hosts = %+v", name, hs)
		}
		if hs[0].Name != name || len(hs[0].Addresses) != 0 || hs[0].attr("chef.unaddressed") != "true" {
			t.Errorf("%s: host = %+v", name, hs[0])
		}
	}
}

func TestChefOptionsPassedToKnife(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	argv := e.fakeKnife(chefFixture, 0)
	e.chefConfig("profile = \"prod\"\nconfig = \"/etc/knife.rb\"\nquery = \"role:web\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	b, _ := os.ReadFile(argv)
	s := "\n" + string(b)
	for _, want := range []string{"\nrole:web\n", "\n--profile\nprod\n", "\n--config\n/etc/knife.rb\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("argv missing %q:\n%s", want, b)
		}
	}
}

func TestChefQueryIsTrimmedBeforeKnife(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	argv := e.fakeKnife(chefFixture, 0)
	// A TOML multi-line string leaves a leading space and a trailing newline.
	e.chefConfig("query = \"\"\"\n  name:*.a-* OR name:*.b-*\n\"\"\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	b, _ := os.ReadFile(argv)
	lines := strings.Split(string(b), "\n")
	if len(lines) < 5 || strings.Join(lines[:5], "|") != "search|node|name:*.a-* OR name:*.b-*|-F|json" {
		t.Errorf("argv = %q", lines)
	}
}

func TestChefCustomKnifeBinary(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefFixture, 0)
	alt := e.writeFile("alt-knife", "#!/bin/sh\necho '{\"results\":1,\"rows\":[{\"data\":{\"name\":\"alt1\",\"fqdn\":\"alt1.example.com\",\"ipaddress\":\"10.9.9.9\"}}]}'\n")
	os.Chmod(alt, 0o755)
	e.chefConfig(fmt.Sprintf("knife = %q\n", alt))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if len(e.searchJSON("alt1")) != 1 {
		t.Error("alt knife not used")
	}
}

func TestChefKnifeFailureKeepsOldDataAndIsStale(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefFixture, 0)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	e.fakeKnife("", 1)
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "chef: failed")
	contains(t, r.stdout, "401 Unauthorized")
	r = e.runC("search", "web1")
	contains(t, r.stdout, "web1.prod.example.com")
	contains(t, r.stdout, "chef (stale)")
}

func TestChefMalformedOutputFailsScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife("not json", 0)
	e.chefConfig("")
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "chef: failed")
}

func TestChefMissingKnifeBinaryFailsScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.chefConfig("knife = \"/nonexistent/knife\"\n")
	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "chef: failed")
}

func TestChefSourceRecordedPolicyfileNode(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefFixture, 0)
	e.chefConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("devdbfailover001a")
	if len(hs) != 1 {
		t.Fatalf("hosts = %+v", hs)
	}
	h := hs[0]
	if h.Name != "devdbfailover001a.us-central1-a.c.etsy-mysql-dev.internal" {
		t.Errorf("host = %+v", h)
	}
	if len(h.Addresses) != 1 || h.Addresses[0].Value != "10.248.0.112" {
		t.Errorf("addresses = %+v", h.Addresses)
	}
	if len(h.Labels) != 0 {
		t.Errorf("labels = %q", h.Labels)
	}
	if h.attr("chef.policy_name") != "devdbfailover" || h.attr("chef.policy_group") != "stable" || h.attr("chef.unaddressed") != "" {
		t.Errorf("attributes = %+v", h.Sources[0].Attributes)
	}
	if len(e.searchJSON("chef.policy_name=devdbfailover")) != 1 {
		t.Error("policy_name Attribute did not match")
	}
}

// A recording of `knife node list -F json` from the live Chef server
// (2026-10-22), cut to four entries; hostnames replaced with example.com
// names. A JSON array of node names, nothing else.
const chefListFixture = `[
  "a9a5ee186d2a",
  "web1.us-central1-c.c.example-web-prod.internal",
  "batch-vm.us-central1-f.c.example-data-prod.internal",
  "test-sandbox.us-central1-b.c.example-ml-dev.internal"
]`

func (e *env) chefListConfig(extra string) {
	e.writeConfig("[[source]]\nname = \"chef\"\ntype = \"chef_list\"\n" + extra)
}

func TestChefListSourceYieldsNameOnlyHosts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefListFixture, 0)
	e.chefListConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hs := e.searchJSON("web1")
	if len(hs) != 1 {
		t.Fatalf("hosts = %+v", hs)
	}
	h := hs[0]
	if h.Name != "web1.us-central1-c.c.example-web-prod.internal" {
		t.Errorf("host = %+v", h)
	}
	if len(h.Addresses) != 0 {
		t.Errorf("addresses = %+v, want none: a node list carries none", h.Addresses)
	}
	if len(h.Sources) != 1 || h.Sources[0].SourceType != "chef" {
		t.Errorf("sources = %+v, want one chef Observation", h.Sources)
	}
	if len(h.Sources[0].Attributes) != 0 {
		t.Errorf("attributes = %+v, want none: a node list carries none", h.Sources[0].Attributes)
	}
	if len(e.searchJSON("a9a5ee186d2a")) != 1 {
		t.Error("short node name dropped")
	}
}

func TestChefListOptionsPassedToKnife(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	argv := e.fakeKnife(chefListFixture, 0)
	e.chefListConfig("profile = \"prod\"\nconfig = \"/etc/knife.rb\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	b, _ := os.ReadFile(argv)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) < 4 || strings.Join(lines[:4], "|") != "node|list|-F|json" {
		t.Errorf("argv = %q, want node list -F json first", lines)
	}
	s := "\n" + string(b)
	for _, want := range []string{"\n--profile\nprod\n", "\n--config\n/etc/knife.rb\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("argv missing %q:\n%s", want, b)
		}
	}
	if strings.Contains(s, "\n-f\n") || strings.Contains(s, "\nsearch\n") {
		t.Errorf("argv has search-only arguments:\n%s", b)
	}
}

func TestChefListHonoursExcludeHosts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefListFixture, 0)
	e.chefListConfig("exclude_hosts = [\"^test-\"]\n")
	r := e.runC("sync")
	if r.code != 0 || !strings.Contains(r.stdout, "1 excluded") {
		t.Fatalf("%+v", r)
	}
	if r := e.runC("search", "--json", "test-sandbox"); r.code != 3 {
		t.Errorf("excluded node still found: %+v", r)
	}
}

func TestChefListKnifeFailureIsReported(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife("", 1)
	e.chefListConfig("")
	r := e.runC("sync")
	if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "401 Unauthorized") {
		t.Errorf("%+v", r)
	}
}

func TestChefListRejectsQuery(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefListFixture, 0)
	e.chefListConfig("query = \"role:web\"\n")
	r := e.runC("sync")
	if r.code == 0 || !strings.Contains(r.stderr, "query not valid for type \"chef_list\"") {
		t.Errorf("%+v", r)
	}
}

func TestChefTypeWithoutMethodIsRejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[[source]]\nname = \"chef\"\ntype = \"chef\"\n")
	r := e.runC("sync")
	if r.code == 0 || !strings.Contains(r.stderr, "unsupported type \"chef\"") {
		t.Errorf("%+v", r)
	}
}

func TestChefListHostConnectsByName(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeKnife(chefListFixture, 0)
	e.chefListConfig("")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r := e.runC("connect", "--dry-run", "web1")
	if r.code != 0 || !strings.Contains(r.stdout, "web1.us-central1-c.c.example-web-prod.internal") {
		t.Errorf("%+v", r)
	}
}
