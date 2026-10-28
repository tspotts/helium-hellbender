package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// samplePath is where `hh sample <source>` keeps the Sample of a Source.
func (e *env) samplePath(source string) string {
	return filepath.Join(e.root, "xdg-cache", "hh", "samples", source+".json")
}

// sampleHosts reads back the Hosts a saved Sample holds.
func (e *env) sampleHosts(source string) []map[string]any {
	e.t.Helper()
	b, err := os.ReadFile(e.samplePath(source))
	if err != nil {
		e.t.Fatal(err)
	}
	var doc struct {
		Hosts []map[string]any `json:"hosts"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		e.t.Fatal(err)
	}
	return doc.Hosts
}

func TestSampleSavesTheFirstThreeHostsWithMode0600AndPrintsPaths(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.relbaseConfig(f.url("/mysqld"), "")

	r := e.runC("sample", "relbase")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if n := len(e.sampleHosts("relbase")); n != 3 {
		t.Errorf("saved %d Hosts, want 3", n)
	}
	st, err := os.Stat(e.samplePath("relbase"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", st.Mode().Perm())
	}
	// Paths in the syntax `fields` takes, each with an example value.
	contains(t, r.stdout, "dataset")
	contains(t, r.stdout, "etsy_certs")
	contains(t, r.stdout, "vitess.etsy_certs_B.tablet_type")
	// Exactly one GET of the configured endpoint.
	reqs := f.requests()
	if len(reqs) != 1 || reqs[0].Path != "/mysqld" || reqs[0].Method != "GET" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestSampleCountAndHostChooseTheHosts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.relbaseConfig(newFakeRelbase(t, relbaseFixture).url("/mysqld"), "")

	if r := e.runC("sample", "relbase", "--count", "1"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if n := len(e.sampleHosts("relbase")); n != 1 {
		t.Errorf("--count 1 saved %d Hosts", n)
	}

	r := e.runC("sample", "relbase", "--host", "devdbfailover001b.us-central1-c.c.etsy-mysql-dev.internal")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	hosts := e.sampleHosts("relbase")
	if len(hosts) != 1 || !strings.HasPrefix(hosts[0]["host"].(string), "devdbfailover001b") {
		t.Errorf("--host saved %v", hosts)
	}

	r = e.runC("sample", "relbase", "--host", "nosuchhost")
	if r.code != 1 {
		t.Errorf("unknown --host: %+v", r)
	}
	contains(t, r.stderr, "nosuchhost")
}

func TestSampleSurvivesClearCache(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.relbaseConfig(newFakeRelbase(t, relbaseFixture).url("/mysqld"), "")
	if r := e.runC("sample", "relbase"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := e.runC("clear-cache"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(e.samplePath("relbase")); err != nil {
		t.Errorf("clear-cache removed the Sample: %v", err)
	}
}

func TestSampleDoesNotTouchTheCache(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.relbaseConfig(newFakeRelbase(t, relbaseFixture).url("/mysqld"), "")
	if r := e.runC("sample", "relbase"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := e.runC("search"); strings.TrimSpace(r.stdout) != "" {
		t.Errorf("search after sample shows Hosts:\n%s", r.stdout)
	}
}

func TestSampleUsageErrors(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.relbaseConfig(newFakeRelbase(t, relbaseFixture).url("/mysqld"), "")
	for _, args := range [][]string{
		{"sample"},
		{"sample", "nosuch"},
		{"sample", "relbase", "extra"},
		{"sample", "relbase", "--count", "0"},
		{"sample", "relbase", "--count", "x"},
		{"sample", "relbase", "--count"},
		{"sample", "relbase", "--bogus"},
	} {
		if r := e.runC(args...); r.code != 2 || r.stdout != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestSampleOfAFailingSourceExitsOneAndSavesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	f.set(500, "boom")
	e.relbaseConfig(f.url("/mysqld"), "")
	r := e.runC("sample", "relbase")
	if r.code != 1 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stderr, "HTTP")
	if _, err := os.Stat(e.samplePath("relbase")); err == nil {
		t.Error("a Sample was saved")
	}
}
