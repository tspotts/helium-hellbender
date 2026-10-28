package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

var savedSource = "[[source]]\nname = \"a\"\ntype = \"inventory\"\npaths = [\"x\"]\n" + ExampleTemplates("inventory")

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readConfig(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSetSettingsEditsOnlyTheNamedLinesOfTheExampleConfig(t *testing.T) {
	path := writeConfig(t, Example)
	err := SetSettings(path, []settings.Change{
		{Key: "picker_layout", Value: `"auto"`},
		{Key: "picker_autocomplete", Value: "false"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Settings.PickerLayout != "auto" || cfg.Settings.PickerAutocomplete {
		t.Fatalf("Settings = %+v", cfg.Settings)
	}
	old, got := strings.Split(Example, "\n"), strings.Split(readConfig(t, path), "\n")
	if len(old) != len(got) {
		t.Fatalf("%d lines became %d", len(old), len(got))
	}
	var differ []string
	for i := range old {
		if old[i] != got[i] {
			differ = append(differ, got[i])
		}
	}
	if len(differ) != 2 || differ[0] != `picker_layout = "auto"` || differ[1] != `picker_autocomplete = false` {
		t.Fatalf("changed lines: %q", differ)
	}
}

func TestSetSettingsKeepsATrailingComment(t *testing.T) {
	path := writeConfig(t, "[settings]\npicker_layout = \"stacked\" # I like it tall\n\n"+savedSource)
	if err := SetSettings(path, []settings.Change{{Key: "picker_layout", Value: `"auto"`}}); err != nil {
		t.Fatal(err)
	}
	if got := readConfig(t, path); !strings.Contains(got, "picker_layout = \"auto\" # I like it tall\n") {
		t.Fatalf("config:\n%s", got)
	}
}

func TestSetSettingsPrefersTheActiveLineToACommentedOne(t *testing.T) {
	path := writeConfig(t, "[settings]\n#picker_layout = \"stacked\"\npicker_layout = \"auto\"\n\n"+savedSource)
	if err := SetSettings(path, []settings.Change{{Key: "picker_layout", Value: `"side-by-side"`}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil { // a second picker_layout would not load
		t.Fatal(err)
	}
	if got := readConfig(t, path); !strings.Contains(got, "#picker_layout = \"stacked\"\npicker_layout = \"side-by-side\"\n") {
		t.Fatalf("config:\n%s", got)
	}
}

func TestSetSettingsLeavesAKeyOfASourceTableAlone(t *testing.T) {
	path := writeConfig(t, "[settings]\n\n"+savedSource+"#tile_flow = \"x\"\n")
	if err := SetSettings(path, []settings.Change{{Key: "tile_flow", Value: `"columns"`}}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Settings.TileFlow != "columns" || !strings.HasSuffix(readConfig(t, path), "#tile_flow = \"x\"\n") {
		t.Fatalf("config:\n%s", readConfig(t, path))
	}
}

func TestSetSettingsAddsAKeyTheTableLacks(t *testing.T) {
	path := writeConfig(t, "[settings]\nauto_sync = false\n\n"+savedSource)
	if err := SetSettings(path, []settings.Change{{Key: "tile_flow", Value: `"columns"`}}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Settings.TileFlow != "columns" || cfg.Settings.AutoSync {
		t.Fatalf("Settings = %+v", cfg.Settings)
	}
}

func TestSetSettingsAddsTheTableAConfigLacks(t *testing.T) {
	path := writeConfig(t, savedSource)
	err := SetSettings(path, []settings.Change{
		{Key: "picker_layout", Value: `"auto"`},
		{Key: "tile_flow", Value: `"columns"`},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Settings.PickerLayout != "auto" || cfg.Settings.TileFlow != "columns" || len(cfg.Sources) != 1 {
		t.Fatalf("config = %+v", cfg)
	}
	if got := readConfig(t, path); strings.Index(got, "picker_layout") > strings.Index(got, "tile_flow") {
		t.Fatalf("keys are not in the order given:\n%s", got)
	}
}

func TestSetSettingsRefusesAValueTheConfigWouldNotLoad(t *testing.T) {
	path := writeConfig(t, Example)
	err := SetSettings(path, []settings.Change{{Key: "picker_layout", Value: `"sideways"`}})
	if err == nil || !strings.Contains(err.Error(), "picker_layout") {
		t.Fatalf("err = %v", err)
	}
	if got := readConfig(t, path); got != Example {
		t.Fatal("a refused change altered the file")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*")); len(left) != 1 {
		t.Fatalf("files left beside the config: %v", left)
	}
}

func TestSetSettingsWritesThroughASymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "hh.toml")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(Example), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := SetSettings(link, []settings.Change{{Key: "tile_flow", Value: `"columns"`}}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the symlink was replaced: %v %v", fi, err)
	}
	if !strings.Contains(readConfig(t, target), `tile_flow = "columns"`) {
		t.Fatal("the file behind the symlink was not changed")
	}
}

func TestWriteExampleCreatesTheDirectoryAndAConfigThatLoads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "xdg", "hh", "config.toml")
	if err := WriteExample(path); err != nil {
		t.Fatal(err)
	}
	if got := readConfig(t, path); got != Example {
		t.Fatal("the file is not the example config")
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("the example config does not load: %v", err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", fi.Mode(), err)
	}
}

func TestWriteExampleNeverReplacesAFile(t *testing.T) {
	path := writeConfig(t, savedSource)
	err := WriteExample(path)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v, want one that is fs.ErrExist", err)
	}
	if got := readConfig(t, path); got != savedSource {
		t.Fatal("the existing file was changed")
	}
}

func TestSetSettingsKeepsTheFileMode(t *testing.T) {
	path := writeConfig(t, Example)
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SetSettings(path, []settings.Change{{Key: "tile_flow", Value: `"columns"`}}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, %v", fi.Mode(), err)
	}
}
