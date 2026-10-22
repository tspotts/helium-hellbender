package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tileFlowHost is the Host the tile_flow demo shows: observed by Chef and by
// many inventory Scopes, so there are more Source tiles than fit and the three
// flows arrange them differently.
const tileFlowHost = "mesh-01.prod.example.com"

func TestDemoTileFlowHostHasManySourceTiles(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `hh search --json 'mesh-01'`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var hosts []struct {
		Name    string `json:"name"`
		Sources []struct {
			Scope string `json:"scope"`
		} `json:"sources"`
	}
	if err := json.Unmarshal([]byte(out), &hosts); err != nil {
		t.Fatalf("search --json: %v\n%s", err, out)
	}
	if len(hosts) != 1 || hosts[0].Name != tileFlowHost {
		t.Fatalf("mesh-01 matched %+v, want only %s", hosts, tileFlowHost)
	}
	if n := len(hosts[0].Sources); n < 7 {
		t.Errorf("%s has %d Source tiles, want at least 7:\n%s", tileFlowHost, n, out)
	}
}

func TestTileFlowTapeShowsEachConfigLineBeforeItsRun(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/tile_flow.tape"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	contains(t, src, "Output docs/assets/demos/tile_flow.gif")
	// Each value is typed as a visible config line, in this order, and each is
	// followed by a run of the picker on the same host.
	pos := 0
	for _, flow := range []string{"strips", "columns", "packed-columns"} {
		line := `tile_flow = \"` + flow + `\"`
		i := strings.Index(src[pos:], line)
		if i < 0 {
			t.Fatalf("tape has no visible %q after offset %d", line, pos)
		}
		pos += i + len(line)
		j := strings.Index(src[pos:], `Type "hh"`)
		if j < 0 {
			t.Fatalf("no picker run after %s config line", flow)
		}
		pos += j
		k := strings.Index(src[pos:], `Type "mesh-01"`)
		if k < 0 {
			t.Fatalf("picker run after %s config line does not query mesh-01", flow)
		}
		pos += k
	}
}

func TestTileFlowGIFIsSmallAndDocumented(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	fi, err := os.Stat(filepath.Join(root, "docs/assets/demos/tile_flow.gif"))
	if err != nil {
		t.Fatal(err)
	}
	// A pointer-only checkout passes too: the pointer is tiny.
	if fi.Size() > 1_500_000 {
		t.Errorf("tile_flow.gif is %d bytes, want under about 1.5 MB", fi.Size())
	}
	ui, err := os.ReadFile(filepath.Join(root, "docs/ui.md"))
	if err != nil {
		t.Fatal(err)
	}
	section := string(ui)
	i := strings.Index(section, "## Tile flows")
	if i < 0 {
		t.Fatal("docs/ui.md has no Tile flows section")
	}
	section = section[i+len("## Tile flows"):]
	if j := strings.Index(section, "\n## "); j >= 0 {
		section = section[:j]
	}
	contains(t, section, "assets/demos/tile_flow.gif")
	cfg, err := os.ReadFile(filepath.Join(root, "docs/configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(cfg), "assets/demos/tile_flow.gif")
}
