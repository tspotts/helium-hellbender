package settings

import (
	"strings"
	"testing"
)

func TestEveryTileFlowNameResolvesAndEveryTileFlowHasAName(t *testing.T) {
	names := TileFlowNames()
	if len(names) == 0 {
		t.Fatal("no tile flow names")
	}
	for _, name := range names {
		f, err := ParseTileFlow(name)
		if err != nil {
			t.Errorf("ParseTileFlow(%q): %v", name, err)
			continue
		}
		if f.String() != name {
			t.Errorf("ParseTileFlow(%q).String() = %q", name, f.String())
		}
	}
	for f := TileFlow(0); f < tileFlowCount; f++ {
		if f.String() == "" {
			t.Errorf("TileFlow %d has no name", f)
			continue
		}
		back, err := ParseTileFlow(f.String())
		if err != nil || back != f {
			t.Errorf("TileFlow %d: name %q parses to %d, %v", f, f.String(), back, err)
		}
	}
	if len(names) != int(tileFlowCount) {
		t.Errorf("%d names for %d Tile flows", len(names), tileFlowCount)
	}
}

func TestTileFlowNamesAndDefault(t *testing.T) {
	if got := strings.Join(TileFlowNames(), ","); got != "strips,columns,packed-columns" {
		t.Errorf("names = %s", got)
	}
	if DefaultTileFlow != TileFlowStrips || DefaultTileFlow.String() != "strips" {
		t.Errorf("default = %v", DefaultTileFlow)
	}
	if (PickerOptions{}).TileFlow != DefaultTileFlow {
		t.Error("zero PickerOptions is not the default Tile flow")
	}
}

func TestParseTileFlowRejectsAnUnknownNameInTheStandardWording(t *testing.T) {
	_, err := ParseTileFlow("x")
	want := `tile_flow: unknown flow "x" (want strips, columns or packed-columns)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}
