package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// enumSetting is an enum setting the docs must cover. uiTable says docs/ui.md
// has a per-value table for it.
type enumSetting struct {
	key     string
	names   []string
	uiTable bool
}

func enumSettings() []enumSetting {
	return []enumSetting{
		{key: "picker_layout", names: LayoutNames(), uiTable: true},
		{key: "tile_flow", names: TileFlowNames(), uiTable: true},
		{key: "picker_highlight", names: HighlightNames(), uiTable: true},
		{key: "picker_empty_choices", names: EmptyChoicesNames(), uiTable: true},
		{key: "picker_selection", names: SelectionStyleNames(), uiTable: true},
	}
}

func readDoc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEveryEnumSettingValueIsDocumented(t *testing.T) {
	config, ui := readDoc(t, "configuration.md"), readDoc(t, "ui.md")
	for _, s := range enumSettings() {
		for _, name := range s.names {
			quoted := "`\"" + name + "\"`"
			if !strings.Contains(config, quoted) {
				t.Errorf("docs/configuration.md does not mention %s value %s", s.key, quoted)
			}
			if s.uiTable && !strings.Contains(ui, quoted) {
				t.Errorf("docs/ui.md does not mention %s value %s", s.key, quoted)
			}
		}
	}
}
