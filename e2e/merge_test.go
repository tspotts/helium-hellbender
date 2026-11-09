package e2e

import (
	"encoding/json/v2"
	"testing"
)

type mergedHost struct {
	Name    string         `json:"name"`
	Aliases []string       `json:"aliases"`
	Sources []mergedSource `json:"sources"`
}

type mergedSource struct {
	Source     string         `json:"source"`
	Scope      string         `json:"scope"`
	Name       string         `json:"name"`
	Attributes map[string]any `json:"attributes"`
	Rows       []struct {
		Label  string `json:"label"`
		Values any    `json:"values"`
	} `json:"rows"`
}

// attr is what the Source collected under a name: an Attribute of a Source not
// yet on Templates, or the values of a stored row.
func (s mergedSource) attr(name string) any {
	for _, r := range s.Rows {
		if r.Label == name {
			return r.Values
		}
	}
	return s.Attributes[name]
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
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + a + "\", \"" + b + "\"]\n" + invT())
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
	// Each Source keeps the Attributes it collected; nothing is merged.
	envs := map[string]string{}
	for _, s := range h.Sources {
		envs[s.Scope[len(s.Scope)-5:]], _ = s.attr("env").(string)
	}
	if envs["a.ini"] != "live" || envs["b.ini"] != "prod" {
		t.Errorf("per-Source env attributes = %v", envs)
	}

	// Filter terms match the Attribute of any Source.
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

func TestSourcesNeverOverrideEachOther(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeChef(chefFixture()...)
	inv := e.writeFile("inv/a.ini", "web1 ansible_host=10.1.2.3 env=live\n")
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + inv + "\"]\n" + invT() + e.chefSource(""))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	hosts := searchMerged(t, e, "web1")
	if len(hosts) != 1 || len(hosts[0].Sources) != 2 {
		t.Fatalf("%+v", hosts)
	}
	// Tile order is fixed: inventory, then chef.
	if hosts[0].Sources[0].Source != "inv" || hosts[0].Sources[1].Source != "chef" {
		t.Errorf("source order = %+v", hosts[0].Sources)
	}
	if hosts[0].Sources[0].attr("env") != "live" || hosts[0].Sources[1].attr("policy_group") != "prod" {
		t.Errorf("attributes = %+v", hosts[0].Sources)
	}
	// Both stay searchable.
	if got := searchMerged(t, e, "env:live"); len(got) != 1 {
		t.Errorf("env:live -> %+v", got)
	}
	if got := searchMerged(t, e, "policy_group:prod"); len(got) != 1 {
		t.Errorf("policy_group:prod -> %+v", got)
	}
}

func TestSourcePriorityIsAnUnknownConfigKey(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\nsource_priority = [\"inventory\", \"chef\"]\n[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"/x\"]\n" + invT())
	r := e.runC("sync")
	if r.code != 1 {
		t.Fatalf("exit = %d, %+v", r.code, r)
	}
	contains(t, r.stderr, "unknown config keys")
	contains(t, r.stderr, "source_priority")
}
