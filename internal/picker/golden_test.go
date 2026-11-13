package picker

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// Golden frames pin the exact bytes of Model.View for every Highlight style,
// so a change that claims to leave the output alone can prove it. They are
// generated from our own View, not recorded from an external tool, so the
// UNVERIFIED rule does not apply. Regenerate with
//
//	go test ./internal/picker -run Golden -update
var update = flag.Bool("update", false, "rewrite the golden frames in testdata/golden")

const goldenDir = "testdata/golden"

const goldenHeader = "# Golden frame of Model.View, generated from our own View, not a recording of an external tool.\n" +
	"# ESC is written as ␛. Regenerate: go test ./internal/picker -run Golden -update\n"

// goldenPhases are the Phases an animated style is framed at: the start, the
// first steps, the /2 and /3 hash steps and the 16-cell gradient wrap.
var goldenPhases = []int{0, 1, 2, 3, 5, 16, 17, 100}

// goldenUnpinned says whether style hs is left out of the golden frames.
// Binarypath's digits travel along paths that tuiffects works out in floats,
// and the same seed gives different frames on amd64 and arm64 (the arm64
// compiler fuses multiply-adds), so no one set of bytes holds on both. Its
// behaviour is held by the tests in tte_test.go instead.
func goldenUnpinned(hs settings.Highlight) bool { return hs == settings.HighlightBinarypath }

// goldenLayouts are the Layouts a frame is taken in, never auto, with the size
// each is drawn at.
var goldenLayouts = []struct {
	name          string
	layout        settings.Layout
	width, height int
}{
	{"stacked", settings.LayoutStacked, 80, 24},
	{"side-by-side", settings.LayoutSideBySide, 120, 30},
}

// goldenFixture is one set of Hosts and the Query and Selection drawn over it.
type goldenFixture struct {
	name   string
	hosts  []model.Host
	query  string
	cursor int
}

// reporterFixture is shaped like the profile that was reported: more than a
// screenful of Relbase-like Hosts and a Query that matches every visible row.
func reporterFixture() goldenFixture {
	var hs []model.Host
	for i := 1; i <= 40; i++ {
		hs = append(hs, model.Host{
			Name:      fmt.Sprintf("relbase-%03d.prod.example.com", i),
			Addresses: []model.Address{{Kind: model.KindInternal, Value: fmt.Sprintf("10.1.0.%d", i)}},
			Sources: []model.Provenance{{
				Source: "relbase", SourceType: "relbase", Scope: "prod",
				Rows: []model.Row{{Label: "release", Values: model.Values{fmt.Sprintf("2026.%02d", i)}}, {Label: "role", Values: model.Values{"web"}}},
			}},
		})
	}
	return goldenFixture{name: "reporter", hosts: hs, query: "relbase"}
}

// mixedFixture covers what the reporter-shaped set does not: several Sources,
// large tiles, Filter terms, a multibyte name, a Label and a Selection that is
// not row 0, with matched runs that start above 0.
func mixedFixture() goldenFixture {
	// Rows are stored in the order the tile draws them: plain rows, then the
	// Row group.
	var rows []model.Row
	for i := 0; i < 5; i++ {
		rows = append(rows, model.Row{Label: fmt.Sprintf("attr_%02d", i), Values: model.Values{fmt.Sprintf("value-%d", i), "second"}})
	}
	rows = append(rows,
		model.Row{Label: "team", Values: model.Values{"storage"}, Group: "labels"},
		model.Row{Label: "cluster", Values: model.Values{"db"}, Group: "labels"})
	gcp := func(scope string) model.Provenance {
		return model.Provenance{Source: "gcp", SourceType: "gcp", Scope: scope,
			Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.9"}},
			Rows:      rows}
	}
	chef := model.Provenance{Source: "chef", SourceType: "chef", Scope: "chef.example.com",
		Rows: []model.Row{{Label: "environment", Values: model.Values{"prod"}}, {Label: "policy_group", Values: model.Values{"stable"}}}}
	inv := model.Provenance{Source: "inv", SourceType: "inventory", Scope: "dc1",
		Rows: []model.Row{{Label: "rack", Values: model.Values{"r12"}}}}
	relbase := model.Provenance{Source: "relbase", SourceType: "relbase", Scope: "prod", Stale: true,
		Rows: []model.Row{{Label: "release", Values: model.Values{"2026.10"}}}}
	hs := []model.Host{
		{Name: "app-db-01.example.com", Sources: []model.Provenance{gcp("proj-a"), chef}},
		{Name: "api-db-02.example.com", Sources: []model.Provenance{gcp("proj-b"), inv}},
		{Name: "サーバー-db-03.example.com", Sources: []model.Provenance{gcp("proj-c"), chef, relbase}},
		{Name: "cache-db-04.example.com", Sources: []model.Provenance{gcp("proj-d")}},
		{Name: "edge-db-05.example.com", Sources: []model.Provenance{chef, inv}},
	}
	return goldenFixture{name: "mixed", hosts: hs, query: "name:db source:gcp", cursor: 3}
}

// goldenModel is the picker over f in layout l, Phase p.
func goldenModel(f goldenFixture, hs settings.Highlight, l settings.Layout, phase int) Model {
	m := New(func(q string) []model.Host { return search.Run(f.hosts, search.Parse(q)) }, f.query)
	m.Cursor = f.cursor
	m.Options.Highlight = hs
	m.Options.Layout = l
	m.Phase = phase
	return m
}

// goldenText renders a frame for a golden file: ESC as ␛, so diffs read.
func goldenText(frame string) string {
	return strings.ReplaceAll(frame, "\x1b", "␛")
}

// checkGolden compares got with the file name in testdata/golden, or writes it
// under -update.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join(goldenDir, name)
	if *update {
		if err := os.MkdirAll(goldenDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if string(want) == got {
		return
	}
	wl, gl := strings.Split(string(want), "\n"), strings.Split(got, "\n")
	for i := 0; i < max(len(wl), len(gl)); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			t.Fatalf("%s differs at line %d (of %d, want %d)\nwant: %s\n got: %s", name, i+1, len(gl), len(wl), w, g)
		}
	}
}

func TestGoldenViewFrames(t *testing.T) {
	fixtures := []goldenFixture{reporterFixture(), mixedFixture()}
	for hs := settings.HighlightUnderline; hs.String() != ""; hs++ {
		if goldenUnpinned(hs) {
			continue
		}
		phases := []int{0}
		if Animated(hs) {
			phases = goldenPhases
		}
		for _, l := range goldenLayouts {
			t.Run(hs.String()+"-"+l.name, func(t *testing.T) {
				var b strings.Builder
				b.WriteString(goldenHeader)
				for _, f := range fixtures {
					for _, phase := range phases {
						m := goldenModel(f, hs, l.layout, phase)
						fmt.Fprintf(&b, "== %s phase %d %dx%d ==\n%s\n", f.name, phase, l.width, l.height, goldenText(m.View(l.width, l.height)))
					}
				}
				if hs == settings.HighlightUnderline {
					m := goldenModel(fixtures[0], hs, l.layout, 0)
					m.CaretOn = true
					fmt.Fprintf(&b, "== %s caret on %dx%d ==\n%s\n", fixtures[0].name, l.width, l.height, goldenText(m.View(l.width, l.height)))
				}
				checkGolden(t, hs.String()+"-"+l.name+".txt", b.String())
			})
		}
	}
}

func TestGoldenAnimatedSweepDigests(t *testing.T) {
	f := reporterFixture()
	for hs := settings.HighlightUnderline; hs.String() != ""; hs++ {
		if !Animated(hs) || goldenUnpinned(hs) {
			continue
		}
		t.Run(hs.String(), func(t *testing.T) {
			var b strings.Builder
			b.WriteString(goldenHeader)
			b.WriteString("# sha256 of View over the reporter-shaped set at Phase 0..199, per Layout\n")
			for _, l := range goldenLayouts {
				h := sha256.New()
				for phase := 0; phase < 200; phase++ {
					h.Write([]byte(goldenModel(f, hs, l.layout, phase).View(l.width, l.height)))
				}
				fmt.Fprintf(&b, "%s %x\n", l.name, h.Sum(nil))
			}
			checkGolden(t, hs.String()+"-digest.txt", b.String())
		})
	}
}
