package e2e

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tileFlowHost is the Host the tile_flow demos show: observed by Chef and by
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

// The three tile_flow demos are recorded the same way, so they compare fairly:
// the same host, the same terminal height.
func TestTileFlowDemosQueryTheSameHostInTheSameTerminal(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	var height int
	for _, flow := range []string{"strips", "columns", "packed-columns"} {
		b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/tile_flow_"+flow+".tape"))
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		contains(t, src, `Type "mesh-01"`)
		notContains(t, src, "tile_flow = ")
		h := setSize(t, src, "Height")
		if height != 0 && h != height {
			t.Errorf("%s: terminal height %d, the others %d", flow, h, height)
		}
		height = h
		if strings.Index(src, "Set Height") > strings.Index(src, "Source scripts/demo/prelude.tape") {
			t.Errorf("%s: Set Height comes after the prelude and vhs would ignore it", flow)
		}
	}
}
