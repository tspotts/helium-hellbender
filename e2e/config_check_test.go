package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// gcpRichInstance is an instance with every field the Example's gcp Templates
// read. UNVERIFIED: guessed shape (the fakes' instances carry no id, machineType
// or accessConfigs; the GCP recording of #235 has all three).
func gcpRichInstance(project, name, zone, ip string) string {
	return fmt.Sprintf(`{"id":"123456","name":%q,"zone":"https://x/projects/%s/zones/%s","machineType":"https://x/projects/%s/zones/%s/machineTypes/n2-standard-4","labels":{"env":"prod"},"networkInterfaces":[{"networkIP":%q,"accessConfigs":[{"natIP":"203.0.113.9"}]}]}`,
		name, project, zone, project, zone, ip)
}

const checkInventory = "[web]\nweb1.corp.example.com ansible_host=10.0.0.1 role=web\n[db]\ndb1.corp.example.com ansible_host=10.0.0.2 role=db\n"

// invCheckConfig is one inventory Source whose Templates are the Example's
// with the replacements applied.
func (e *env) invCheckConfig(replace ...string) {
	e.t.Helper()
	p := e.writeFile("check.ini", checkInventory)
	tmpl := strings.NewReplacer(replace...).Replace(invT())
	e.writeConfig(fmt.Sprintf("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [%q]\n%s", p, tmpl))
}

func (e *env) sampleThenCheck(source string, sampleArgs ...string) result {
	e.t.Helper()
	if r := e.runC(append([]string{"sample", source}, sampleArgs...)...); r.code != 0 {
		e.t.Fatalf("sample: %+v", r)
	}
	return e.runC("config", "check")
}

// The Example config, written out by hh example-config and pointed at a real
// inventory file, passes the check against a Sample of that inventory.
func TestExampleConfigOutputPassesTheCheckForInventory(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("check.ini", checkInventory)
	ex := e.run("example-config").stdout
	if !strings.Contains(ex, `"~/inventory/*.ini"`) {
		t.Fatalf("the Example changed shape:\n%s", ex)
	}
	e.writeConfig(strings.Replace(ex, `"~/inventory/*.ini"`, fmt.Sprintf("%q", p), 1))
	if r := e.sampleThenCheck("static"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestExampleConfigPassesTheCheckForGCPChefAndRelbaseAgainstTheFakes(t *testing.T) {
	t.Parallel()
	t.Run("gcp", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		f := newFakeGCP(t)
		e.gcpEnv(f)
		e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [\"p1\"]\n" + gcpT())
		f.set("p1", 200, gcpItems("", map[string][]string{"z1": {gcpRichInstance("p1", "a-host", "z1", "10.0.0.1")}}))
		if r := e.sampleThenCheck("gcp"); r.code != 0 {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("chef", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.fakeChef(chefFixture()...)
		e.chefConfig("")
		// All four nodes: the Example's keys[2] reads the node's short .name,
		// which only dbfailover001a is dotted enough to qualify.
		if r := e.sampleThenCheck("chef", "--count", "4"); r.code != 0 {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("relbase", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.relbaseConfig(newFakeRelbase(t, relbaseFixture).url("/mysqld"), "")
		if r := e.sampleThenCheck("relbase"); r.code != 0 {
			t.Fatalf("%+v", r)
		}
	})
}

func TestCheckRunsOfflineOnTheSampleOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.relbaseConfig(f.url("/mysqld"), "")
	if r := e.runC("sample", "relbase"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	before := len(f.requests())
	f.srv.Close()
	if r := e.runC("config", "check"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if n := len(f.requests()); n != before {
		t.Errorf("check made %d requests", n-before)
	}
}

func TestCheckReportsAMissingSampleAndExitsOne(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig()
	r := e.runC("config", "check")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout+r.stderr, "hh sample inv")
}

func TestCheckReportsABlankHostNameWithTheTypoHint(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig(`host_name = "{{ .name }}"`, `host_name = "{{ .nme }}"`)
	r := e.sampleThenCheck("inv")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "host_name")
	contains(t, r.stdout, "likely typo")
	contains(t, r.stdout, ".nme")
}

func TestCheckReportsARepeatedHostName(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig(`host_name = "{{ .name }}"`, `host_name = "same"`)
	r := e.sampleThenCheck("inv")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, `"same"`)
}

func TestCheckReportsAKeyEmptyForEveryHostAndALabelAsAHint(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig(`"{{ qualified .vars.ansible_host }}"`, `"{{ .vars.ansible_hots }}"`,
		`{{ range .groups | sort }}group={{ . }}\n{{ end }}`, `group={{ .grups }}\n`)
	r := e.sampleThenCheck("inv")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "keys[0]")
	contains(t, r.stdout, "likely typo")
	contains(t, r.stdout, ".vars.ansible_hots")
	contains(t, r.stdout, `inv: hint: tile label "group" is empty for every sampled Host`)
}

// A label that is empty for every sampled Host is advisory: the Scope may not
// have that fact, so the check still passes.
func TestCheckReportsAnEmptyLabelAsAHintThatDoesNotFailTheRun(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig(`{{ range .groups | sort }}group={{ . }}\n{{ end }}`, `group={{ .grups }}\n`)
	r := e.sampleThenCheck("inv")
	if r.code != 0 {
		t.Fatalf("a hint must not fail the run: %+v", r)
	}
	contains(t, r.stdout, `inv: hint: tile label "group" is empty for every sampled Host`)
	contains(t, r.stdout, "inv: ok")
	notContains(t, r.stderr, "problem")
}

// A tile that renders no row for any sampled Host is a problem, with the typo hint.
func TestCheckReportsATileThatRendersNoRowForEveryHost(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig(`tile = "{{ range .groups | sort }}group={{ . }}\n{{ end }}{{ range sort (keys .vars) }}{{ . }}={{ index $.vars . }}\n{{ end }}"`,
		`tile = "nope={{ .vars.nosuch }}"`)
	r := e.sampleThenCheck("inv")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "tile is empty for every sampled Host")
	contains(t, r.stdout, "likely typo")
	contains(t, r.stdout, ".vars.nosuch")
}

// A path that some sampled Host has is not a typo, however empty it renders.
func TestCheckDoesNotCallAPathSomeHostHasATypo(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig(`"{{ qualified .vars.ansible_host }}"`, `"{{ if eq .vars.role \"nope\" }}x{{ end }}"`)
	r := e.sampleThenCheck("inv")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "keys[0]")
	if strings.Contains(r.stdout, "likely typo") {
		t.Errorf("hinted a typo for a path both Hosts have:\n%s", r.stdout)
	}
}

func TestCheckReportsATemplateErrorForAHost(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig(`{{ range .groups | sort }}group={{ . }}\n{{ end }}`, `{{ if lt .name 1 }}x{{ end }}\n`)
	r := e.sampleThenCheck("inv")
	if r.code != 1 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stdout, "web1.corp.example.com")
	contains(t, r.stdout, "tile:")
}

// A Chef Sample is whole nodes, so check must apply `fields` as the server
// would: a Template reading a result that `fields` does not ask for is empty.
func TestCheckAppliesChefFields(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.fakeChef(chefFixture()...)
	e.writeConfig(e.chefWith(`tile = "platform_version=`, `tile = "platform={{ .platform }}\nplatform_version=`))
	r := e.sampleThenCheck("chef")
	if r.code != 0 {
		t.Fatalf("an empty label is a hint, not a failure: %+v", r)
	}
	contains(t, r.stdout, `hint: tile label "platform" is empty for every sampled Host`)
}

func TestCheckAppliesGCPFields(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	tmpl := strings.NewReplacer(`"id", `, ``, `"name", `, ``).Replace(gcpT())
	e.writeConfig("[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [\"p1\"]\n" + tmpl)
	f.set("p1", 200, gcpItems("", map[string][]string{"z1": {gcpRichInstance("p1", "a-host", "z1", "10.0.0.1")}}))
	r := e.sampleThenCheck("gcp")
	if r.code != 0 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	// id was not asked for, so the instance_id row is empty.
	contains(t, r.stdout, `hint: tile label "instance_id" is empty for every sampled Host`)
}

func TestConfigRequiresCheckAsItsSubcommand(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.invCheckConfig()
	for _, args := range [][]string{{"config"}, {"config", "nope"}, {"config", "check", "x"}} {
		if r := e.runC(args...); r.code != 2 {
			t.Errorf("%v: exit = %d: %+v", args, r.code, r)
		}
	}
}

func TestExampleConfigTypePrintsOneEntryToAppend(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{"inventory", "gcp", "chef", "relbase"} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			r := e.run("example-config", typ)
			if r.code != 0 {
				t.Fatalf("%+v", r)
			}
			if n := strings.Count(r.stdout, "[[source]]"); n != 1 {
				t.Errorf("%d entries printed:\n%s", n, r.stdout)
			}
			contains(t, r.stdout, fmt.Sprintf("type = %q", typ))
			contains(t, r.stdout, "host_name")
			// Appended to a config, it loads.
			e.writeConfig("[settings]\n\n" + r.stdout)
			if s := e.runC("sources"); s.code != 0 {
				t.Errorf("appended entry does not load: %+v", s)
			}
		})
	}
}

func TestExampleConfigTypeRejectsAnUnknownType(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("example-config", "nope")
	if r.code != 2 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stderr, "inventory")
	contains(t, r.stderr, "relbase")
}

func TestHelpAndCompletionCoverConfigCheckAndExampleConfigTypes(t *testing.T) {
	t.Parallel()
	out := newEnv(t).run("--help").stdout
	for _, want := range []string{"config check", "example-config [type]"} {
		contains(t, out, want)
	}
	for _, shell := range []string{"bash", "zsh"} {
		complete := completer(t, shell)
		if got := complete("hh", "config", ""); got != "check" {
			t.Errorf("%s config = %q", shell, got)
		}
		if got := complete("hh", "example-config", ""); got != "inventory gcp chef relbase" {
			t.Errorf("%s example-config = %q", shell, got)
		}
	}
}

// An inventory with no groups (and no variables but ansible_host) still passes with the Example's
// Templates: its rows are optional, because they can be empty everywhere.
func TestExampleConfigPassesTheCheckForABareInventory(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.writeFile("bare.ini", "web1.corp.example.com ansible_host=10.0.0.1\nweb2.corp.example.com ansible_host=10.0.0.2\n")
	e.writeConfig(exampleSource("bare", "inventory", fmt.Sprintf("paths = [%q]\n", p)))
	if r := e.sampleThenCheck("bare"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
}

// A GCP instance with no zone still gets a host_name from the Example.
func TestExampleGCPHostNameWorksForAnInstanceWithoutAZone(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(exampleSource("gcp", "gcp", "projects = [\"p1\"]\n"))
	f.set("p1", 200, gcpItems("", map[string][]string{"z1": {
		// UNVERIFIED: guessed shape (an instance with no zone field)
		`{"id":"1","name":"nozone","status":"RUNNING","machineType":"https://x/machineTypes/n2","labels":{"a":"b"},"networkInterfaces":[{"networkIP":"10.0.0.7"}]}`,
		gcpRichInstance("p1", "zoned", "z1", "10.0.0.8"),
	}}))
	if r := e.sampleThenCheck("gcp"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var names []string
	for _, h := range e.searchJSON("source:gcp") {
		names = append(names, h.Name)
	}
	slices.Sort(names)
	if got := strings.Join(names, " "); got != "nozone zoned.z1.c.p1.internal" {
		t.Errorf("host names = %q", got)
	}
}
