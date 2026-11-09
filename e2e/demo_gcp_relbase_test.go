package e2e

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// demoHosts runs `hh search --json query` in the demo environment.
func demoHosts(t *testing.T, query string) []jsonHost {
	t.Helper()
	out, code := demoShell(t, `hh search --json '`+query+`'`)
	if code != 0 {
		t.Fatalf("search %q: exit %d:\n%s", query, code, out)
	}
	var hosts []jsonHost
	if err := json.Unmarshal([]byte(out), &hosts); err != nil {
		t.Fatalf("search --json: %v\n%s", err, out)
	}
	return hosts
}

// sourceTypes is the type of every Source tile of h, in order.
func sourceTypes(h jsonHost) []string {
	var types []string
	for _, s := range h.Sources {
		types = append(types, s.SourceType)
	}
	return types
}

func TestDemoEnvHasAllFourSourcesAndSyncsOffline(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `hh sources && hh sync`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{"chef", "ansible", "gcp", "relbase"} {
		contains(t, out, want)
	}
	notContains(t, out, "failed")
}

// The detail view of a host that Chef, inventory and GCP all observe shows
// three tiles, and the GCP one carries Labels (a Row group).
func TestDemoGCPHostsShowChefInventoryAndGCPTiles(t *testing.T) {
	t.Parallel()
	merged := 0
	for _, h := range demoHosts(t, "source:gcp") {
		got := strings.Join(sourceTypes(h), ",")
		if !strings.Contains(got, "chef") {
			continue
		}
		if !strings.Contains(got, "inventory") {
			t.Errorf("%s has tiles %q, want chef, inventory and gcp", h.Name, got)
		}
		merged++
		for _, s := range h.Sources {
			if s.SourceType != "gcp" {
				continue
			}
			labels := 0
			for _, r := range s.Rows {
				if r.Group == "labels" {
					labels++
				}
			}
			if labels == 0 {
				t.Errorf("%s: GCP tile has no Labels", h.Name)
			}
		}
	}
	if merged < 2 || merged > 3 {
		t.Errorf("%d merged hosts have a GCP tile, want two or three", merged)
	}
}

func TestDemoFleetHasGCPOnlyHosts(t *testing.T) {
	t.Parallel()
	only := 0
	for _, h := range demoHosts(t, "source:gcp") {
		if got := sourceTypes(h); len(got) == 1 && got[0] == "gcp" {
			only++
			labels := 0
			for _, r := range h.Sources[0].Rows {
				if r.Group == "labels" {
					labels++
				}
			}
			if labels == 0 {
				t.Errorf("%s: GCP tile has no Labels", h.Name)
			}
		}
	}
	if only < 1 || only > 2 {
		t.Errorf("%d GCP-only hosts, want one or two", only)
	}
}

// A Relbase host's tile has a Row group for each database: db, keyrange and
// tablet_type. At least two hosts serve several databases.
func TestDemoFleetHasRelbaseDatabaseHosts(t *testing.T) {
	t.Parallel()
	hosts := demoHosts(t, "source:relbase")
	if len(hosts) < 3 {
		t.Fatalf("%d Relbase hosts, want a handful", len(hosts))
	}
	several := 0
	for _, h := range hosts {
		if len(h.Sources) != 1 || h.Sources[0].SourceType != "relbase" {
			t.Errorf("%s: tiles %v, want relbase only", h.Name, sourceTypes(h))
			continue
		}
		groups := relGroups(h)
		if len(groups) == 0 {
			t.Errorf("%s: no database Row group: %v", h.Name, relRows(h))
		}
		for _, g := range groups {
			rows := relGroup(h, g)
			for _, k := range []string{"db", "keyrange", "tablet_type"} {
				if rows[k] == nil {
					t.Errorf("%s: group %s has no %s row: %v", h.Name, g, k, rows)
				}
			}
		}
		if len(groups) > 1 {
			several++
		}
	}
	if several < 2 {
		t.Errorf("%d Relbase hosts with several database groups, want at least 2", several)
	}
}

// The demo's GCP Source reaches the demo fake through the test-only endpoint
// override and an authorized_user ADC file, with no gcloud and no real token.
func TestDemoEnvServesGCPThroughADCFileAndEndpointOverride(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `printf '%s\n' "$HH_GCP_ENDPOINT" "$GOOGLE_APPLICATION_CREDENTIALS" && cat "$GOOGLE_APPLICATION_CREDENTIALS" && cat "$HH_CONFIG"`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^http://127\.0\.0\.1:\d+\n`).MatchString(out) {
		t.Errorf("HH_GCP_ENDPOINT is not a loopback URL:\n%s", out)
	}
	contains(t, out, `"type":"authorized_user"`)
	contains(t, out, `type = "gcp"`)
	contains(t, out, `type = "relbase"`)
	if !regexp.MustCompile(`url = "http://127\.0\.0\.1:\d+/mysqld"`).MatchString(out) {
		t.Errorf("config has no loopback relbase url:\n%s", out)
	}
}

// The nested_groups demo is the picture of both nested boxes: a host whose
// GCP tile has a Row group of Labels, and a Relbase host's tile has one for each database.
func TestNestedGroupsDemoShowsBothBoxesAndIsLinkedFromDocs(t *testing.T) {
	t.Parallel()
	tape, err := os.ReadFile(filepath.Join(repoRoot(t), "docs/assets/demos/nested_groups.tape"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(tape), `Type "web-03.prod"`)
	contains(t, string(tape), `Type "mysql-orders-01"`)
	checkDemoGIF(t, "nested_groups.gif", "docs/ui.md")
}

func TestDemoRunnerBuildsWithHhtestAndSaysSo(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	run, err := os.ReadFile(filepath.Join(root, "scripts/demo/run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(run), "-tags hhtest")
	for _, f := range []string{"scripts/demo/run.sh", "scripts/demo/env.sh"} {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		notContains(t, string(b), "shows what ships")
		notContains(t, string(b), "GCP is not faked")
	}
}

func TestFleetTableRejectsUnknownSourceKind(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tsv := filepath.Join(dir, "fleet.tsv")
	row := "bogus\tweb-01.example.com\t10.0.0.1\t-\t-\n"
	if err := os.WriteFile(tsv, []byte(row), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(filepath.Join(repoRoot(t), "scripts/demo/fleet.sh"), tsv, filepath.Join(dir, "out")).CombinedOutput()
	if err == nil {
		t.Fatalf("fleet.sh accepted an unknown source kind:\n%s", out)
	}
	contains(t, string(out), "unknown source bogus")
}

func TestFleetTableAcceptsGCPAndRelbaseKinds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tsv := filepath.Join(dir, "fleet.tsv")
	rows := "gcp\tweb-01.example.com\t10.0.0.1\tenv=prod,team=web\tproject=p zone=us-central1-a machine_type=e2-small instance_id=1\n" +
		"relbase\tmysql-01.example.com\t-\torders,orders_archive\tkeyrange=-80 tablet_type=primary\n"
	if err := os.WriteFile(tsv, []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if b, err := exec.Command(filepath.Join(repoRoot(t), "scripts/demo/fleet.sh"), tsv, out).CombinedOutput(); err != nil {
		t.Fatalf("fleet.sh: %v\n%s", err, b)
	}
	gcp, err := os.ReadFile(filepath.Join(out, "gcp-instances.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"web-01"`, `"env":"prod"`, `"team":"web"`, `"10.0.0.1"`, `us-central1-a`, `e2-small`} {
		contains(t, string(gcp), want)
	}
	rel, err := os.ReadFile(filepath.Join(out, "relbase.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"status":"success"`, `"host":"mysql-01.example.com"`, `"orders_archive"`, `"vt_keyrange":"-80"`, `"tablet_type":"primary"`} {
		contains(t, string(rel), want)
	}
}
