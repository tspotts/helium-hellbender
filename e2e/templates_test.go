package e2e

import (
	"strings"
	"testing"
)

func TestAnInventorySourceWithoutTemplatesFailsAtLoadAndPointsAtExampleConfig(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"x\"]\n")
	r := e.runC("sync")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stderr, "host_name is required")
	contains(t, r.stderr, "hh example-config")
}

func TestAnUnknownTemplateFunctionFailsAtLoad(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"x\"]\nhost_name = '{{ nosuch .name }}'\nkeys = []\n")
	r := e.runC("sync")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stderr, "nosuch")
}

// The user's own keys decide what merges: here a variable the user chose.
func TestObservationsSharingAUserKeyMergeAndTheEarlierEntryNamesTheHost(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "web1.corp.example.com asset=a-17\ndb1.corp.example.com asset=a-18\n")
	b := e.writeFile("b.ini", "web1.legacy.example.org asset=a-17\n")
	tpl := "host_name = '{{ .name }}'\nkeys = ['{{ .vars.asset }}']\n" +
		"[[source.row]]\nlabel = \"asset\"\nvalue = '{{ .vars.asset }}'\n"
	e.writeConfig("[[source]]\nname = \"first\"\ntype = \"inventory\"\npaths = [\"" + a + "\"]\n" + tpl +
		"[[source]]\nname = \"second\"\ntype = \"inventory\"\npaths = [\"" + b + "\"]\n" + tpl)
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	hosts := searchMerged(t, e, "web1")
	if len(hosts) != 1 {
		t.Fatalf("hosts = %+v", hosts)
	}
	if hosts[0].Name != "web1.corp.example.com" || len(hosts[0].Sources) != 2 {
		t.Errorf("host = %+v, want the first entry's name and both Sources", hosts[0])
	}
	if got := searchMerged(t, e, "asset:a-18"); len(got) != 1 || got[0].Name != "db1.corp.example.com" {
		t.Errorf("asset:a-18 -> %+v", got)
	}
	// The key is not drawn as a row, and only the configured rows are stored.
	for _, s := range hosts[0].Sources {
		if len(s.Rows) != 1 || s.Rows[0].Label != "asset" {
			t.Errorf("rows = %+v, want the one configured row", s.Rows)
		}
	}
}

// With no keys, nothing links Observations, though they share a qualified name.
func TestEmptyKeysLinkNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "web1.example.com\n")
	b := e.writeFile("b.ini", "web1.example.com\n")
	e.writeConfig("[[source]]\nname = \"one\"\ntype = \"inventory\"\npaths = [\"" + a + "\"]\nhost_name = '{{ .name }}'\nkeys = []\n" +
		"[[source]]\nname = \"two\"\ntype = \"inventory\"\npaths = [\"" + b + "\"]\nhost_name = '{{ .name }}'\nkeys = []\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if hosts := searchMerged(t, e, "web1"); len(hosts) != 2 {
		t.Errorf("hosts = %+v, want two", hosts)
	}
}

// A Host no Observation names is dropped.
func TestAHostThatNoTemplateNamesIsDropped(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "web1 named=yes\nweb2\n")
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + a + "\"]\nhost_name = '{{ .vars.named }}'\nkeys = []\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	r := e.runC("search")
	contains(t, r.stdout, "yes")
	if strings.Contains(r.stdout, "web2") {
		t.Errorf("web2 is unnamed and must be dropped:\n%s", r.stdout)
	}
}

// A literal label that normalises to a Built-in key loses to it: loading warns
// and the config still works.
func TestALiteralRowLabelShadowedByABuiltInKeyWarnsAtLoad(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "web1.example.com\n")
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + a + "\"]\nhost_name = '{{ .name }}'\nkeys = []\n" +
		"[[source.row]]\nlabel = \"Name\"\nvalue = 'x'\n")
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stderr, `row label "Name"`)
	contains(t, r.stderr, "Built-in key")
}

// A row's label is a Filter key with whitespace turned into "_".
func TestAFilterTermNamesARowByItsLabelWithUnderscores(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "web1.example.com asset=a-17\ndb1.example.com asset=a-18\n")
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + a + "\"]\nhost_name = '{{ .name }}'\nkeys = []\n" +
		"[[source.row]]\nlabel = \"Asset tag\"\nvalue = '{{ .vars.asset }}'\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if got := searchMerged(t, e, "asset_tag:a-18"); len(got) != 1 || got[0].Name != "db1.example.com" {
		t.Errorf("asset_tag:a-18 -> %+v", got)
	}
}
