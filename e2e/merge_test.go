package e2e

import (
	"encoding/json"
	"testing"
)

type mergedHost struct {
	Name        string   `json:"name"`
	Aliases     []string `json:"aliases"`
	Environment string   `json:"environment"`
	SSHUser     string   `json:"ssh_user"`
	Sources     []struct {
		Source string `json:"source"`
		Scope  string `json:"scope"`
		Name   string `json:"name"`
	} `json:"sources"`
	Observed map[string][]struct {
		Value string `json:"value"`
		From  struct {
			Source string `json:"source"`
			Scope  string `json:"scope"`
		} `json:"from"`
	} `json:"observed"`
}

func searchMerged(t *testing.T, e *env, args ...string) []mergedHost {
	t.Helper()
	r := e.runC(append([]string{"search", "--json"}, args...)...)
	if r.code != 0 {
		t.Fatalf("search %v: %+v", args, r)
	}
	var hosts []mergedHost
	if err := json.Unmarshal([]byte(r.stdout), &hosts); err != nil {
		t.Fatalf("json: %v\n%s", err, r.stdout)
	}
	return hosts
}

func TestSameMachineInTwoScopesIsOneHostWithProvenance(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("inv/a.ini", "web1 ansible_host=203.0.113.5 ansible_user=admin env=live\n")
	b := e.writeFile("inv/b.ini", "web1.corp.example.com ansible_host=203.0.113.5 env=prod\n[other]\ndb1 ansible_host=198.51.100.7\n")
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + a + "\", \"" + b + "\"]\nenvironment_var = \"env\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}

	hosts := searchMerged(t, e, "web1")
	if len(hosts) != 1 {
		t.Fatalf("want 1 merged Host, got %+v", hosts)
	}
	h := hosts[0]
	if h.Name != "web1.corp.example.com" || len(h.Aliases) != 1 || h.Aliases[0] != "web1" {
		t.Errorf("name/aliases = %q %v", h.Name, h.Aliases)
	}
	if len(h.Sources) != 2 {
		t.Errorf("sources = %+v", h.Sources)
	}
	if len(h.Observed["environment"]) != 2 {
		t.Errorf("observed environment = %+v", h.Observed)
	}
	if h.SSHUser != "admin" {
		t.Errorf("ssh_user = %q", h.SSHUser)
	}

	// key:value filters match any observed value, not only the winner.
	for _, env := range []string{"live", "prod"} {
		if got := searchMerged(t, e, "env:"+env); len(got) != 1 || got[0].Name != "web1.corp.example.com" {
			t.Errorf("env:%s -> %+v", env, got)
		}
	}
	// A different machine is not swallowed by the merge.
	if got := searchMerged(t, e, "db1"); len(got) != 1 || got[0].Name != "db1" {
		t.Errorf("db1 -> %+v", got)
	}
	// The table shows one row for the merged Host.
	r := e.runC("search", "web1")
	contains(t, r.stdout, "web1.corp.example.com")
	notContains(t, r.stdout, "db1")
}

func TestMergeAcrossSourceTypesFollowsPriority(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ priority, wantEnv string }{
		{"", "live"}, // default: inventory > chef
		{`source_priority = ["chef", "inventory"]`, "prod"},
	} {
		e := newEnv(t)
		e.fakeKnife(chefFixture, 0)
		inv := e.writeFile("inv/a.ini", "web1 ansible_host=10.1.2.3 env=live\n")
		e.writeConfig("[settings]\n" + tc.priority + "\n[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + inv + "\"]\nenvironment_var = \"env\"\n[[source]]\nname = \"chef\"\ntype = \"chef\"\n")
		if r := e.runC("sync"); r.code != 0 {
			t.Fatalf("sync: %+v", r)
		}
		hosts := searchMerged(t, e, "web1")
		if len(hosts) != 1 || len(hosts[0].Sources) != 2 {
			t.Fatalf("priority %q: %+v", tc.priority, hosts)
		}
		if hosts[0].Environment != tc.wantEnv {
			t.Errorf("priority %q: environment = %q, want %q", tc.priority, hosts[0].Environment, tc.wantEnv)
		}
		// Both values stay searchable.
		if got := searchMerged(t, e, "env:live"); len(got) != 1 {
			t.Errorf("env:live -> %+v", got)
		}
		if got := searchMerged(t, e, "env:prod"); len(got) != 1 {
			t.Errorf("env:prod -> %+v", got)
		}
	}
}

func TestSourcePrioritySettingValidatedAndApplied(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\nsource_priority = [\"inventory\", \"nope\"]\n[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"/x\"]\n")
	r := e.runC("sync")
	if r.code != 1 {
		t.Fatalf("exit = %d, %+v", r.code, r)
	}
	contains(t, r.stderr, "source_priority")
}
