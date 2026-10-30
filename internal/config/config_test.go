package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

func load(t *testing.T, body string) (*Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(p)
}

func TestSourceKeysMustBelongToSourceType(t *testing.T) {
	cases := map[string]string{
		"projects on inventory": "[[source]]\nname=\"a\"\ntype=\"inventory\"\npaths=[\"x\"]\nprojects=[\"p\"]\n",
		"paths on gcp":          "[[source]]\nname=\"a\"\ntype=\"gcp\"\nprojects=[\"p\"]\npaths=[\"x\"]\n",
		"query on inventory":    "[[source]]\nname=\"a\"\ntype=\"inventory\"\npaths=[\"x\"]\nquery=\"q\"\n",
		"workers on chef":       "[[source]]\nname=\"a\"\ntype=\"chef\"\nworkers=3\n",
		"url on chef":           "[[source]]\nname=\"a\"\ntype=\"chef\"\nurl=\"https://r/mysqld\"\n",
		"query on gcp":          "[[source]]\nname=\"a\"\ntype=\"gcp\"\nprojects=[\"p\"]\nquery=\"q\"\n",
	}
	for name, body := range cases {
		_, err := load(t, body)
		if err == nil || !strings.Contains(err.Error(), "not valid for type") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestValidSourcesOfEachTypeLoad(t *testing.T) {
	_, err := load(t, "[[source]]\nname=\"i\"\ntype=\"inventory\"\npaths=[\"x\"]\n"+invT()+
		"[[source]]\nname=\"g\"\ntype=\"gcp\"\nprojects=[\"p\"]\nworkers=2\n"+gcpT()+
		"[[source]]\nname=\"c\"\ntype=\"chef\"\nclient_name=\"n\"\nclient_key=\"k.pem\"\nchef_server_url=\"https://chef.example/organizations/o\"\nssl_ca_file=\"ca.pem\"\nquery=\"q\"\n"+ExampleTemplates("chef")+
		"[[source]]\nname=\"c2\"\ntype=\"chef\"\nprofile=\"prod\"\n"+ExampleTemplates("chef")+
		"[[source]]\nname=\"r\"\ntype=\"relbase\"\nurl=\"https://relbase.example/mysqld\"\nquery=\"db_class=etsy_certs\"\n"+relT())
	if err != nil {
		t.Fatal(err)
	}
}

func TestAddressPreferenceValuesAreValidated(t *testing.T) {
	if _, err := load(t, "[settings]\naddress_preference=[\"internal\",\"name\"]\n"); err != nil {
		t.Fatal(err)
	}
	_, err := load(t, "[settings]\naddress_preference=[\"internal\",\"public\"]\n")
	if err == nil || !strings.Contains(err.Error(), `"public"`) {
		t.Errorf("err = %v", err)
	}
}

// ADR 0007: ansible_host stopped being an address kind, so a config naming it
// is a load error.
func TestAddressPreferenceRejectsAnsibleHost(t *testing.T) {
	_, err := load(t, "[settings]\naddress_preference=[\"ansible_host\",\"internal\"]\n")
	if err == nil || !strings.Contains(err.Error(), `unknown address kind "ansible_host" (want internal, external or name)`) {
		t.Errorf("err = %v", err)
	}
}

func TestExcludeHostsIsValidOnEverySourceType(t *testing.T) {
	cfg, err := load(t, "[[source]]\nname=\"i\"\ntype=\"inventory\"\npaths=[\"x\"]\nexclude_hosts=[\"^test-\"]\n"+invT()+
		"[[source]]\nname=\"g\"\ntype=\"gcp\"\nprojects=[\"p\"]\nexclude_hosts=[\"\\\\.sandbox\\\\.\"]\n"+gcpT()+
		"[[source]]\nname=\"c\"\ntype=\"chef\"\nexclude_hosts=[\"a\", \"b\"]\n"+ExampleTemplates("chef"))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"^test-"}, {`\.sandbox\.`}, {"a", "b"}}
	for i, s := range cfg.Sources {
		if strings.Join(s.ExcludeHosts, "|") != strings.Join(want[i], "|") {
			t.Errorf("source %q: ExcludeHosts = %q, want %q", s.Name, s.ExcludeHosts, want[i])
		}
	}
}

func TestExcludeHostsRejectsInvalidRegex(t *testing.T) {
	_, err := load(t, "[[source]]\nname=\"i\"\ntype=\"inventory\"\npaths=[\"x\"]\nexclude_hosts=[\"ok\", \"(unclosed\"]\n")
	if err == nil || !strings.Contains(err.Error(), `source "i"`) || !strings.Contains(err.Error(), "exclude_hosts") || !strings.Contains(err.Error(), "(unclosed") {
		t.Errorf("err = %v", err)
	}
}

func TestPickerLayoutDefaultsToStackedAndAcceptsItsThreeValues(t *testing.T) {
	cfg, err := load(t, "")
	if err != nil || cfg.Settings.PickerLayout != "stacked" {
		t.Fatalf("default = %q, %v", cfg.Settings.PickerLayout, err)
	}
	for _, v := range []string{"stacked", "side-by-side", "auto"} {
		cfg, err := load(t, "[settings]\npicker_layout=\""+v+"\"\n")
		if err != nil || cfg.Settings.PickerLayout != v {
			t.Errorf("%s: got %q, %v", v, cfg.Settings.PickerLayout, err)
		}
	}
}

func TestPickerLayoutRejectsUnknownValue(t *testing.T) {
	_, err := load(t, "[settings]\npicker_layout=\"sideways\"\n")
	want := `picker_layout: unknown layout "sideways" (want stacked, side-by-side or auto)`
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("err = %v, want suffix %s", err, want)
	}
}

func TestPickerOptionsResolveTheLayoutSetting(t *testing.T) {
	for name, want := range map[string]settings.Layout{"stacked": settings.LayoutStacked, "side-by-side": settings.LayoutSideBySide, "auto": settings.LayoutAuto} {
		cfg, err := load(t, "[settings]\npicker_layout=\""+name+"\"\n")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := cfg.Settings.PickerOptions().Layout; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestTileFlowDefaultsToStripsAndAcceptsItsThreeValues(t *testing.T) {
	cfg, err := load(t, "")
	if err != nil || cfg.Settings.TileFlow != "strips" {
		t.Fatalf("default = %q, %v", cfg.Settings.TileFlow, err)
	}
	for _, v := range []string{"strips", "columns", "packed-columns"} {
		cfg, err := load(t, "[settings]\ntile_flow=\""+v+"\"\n")
		if err != nil || cfg.Settings.TileFlow != v {
			t.Errorf("%s: got %q, %v", v, cfg.Settings.TileFlow, err)
		}
	}
}

func TestPickerOptionsResolveTheTileFlowSetting(t *testing.T) {
	for name, want := range map[string]settings.TileFlow{"strips": settings.TileFlowStrips, "columns": settings.TileFlowColumns, "packed-columns": settings.TileFlowPackedColumns} {
		cfg, err := load(t, "[settings]\ntile_flow=\""+name+"\"\n")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := cfg.Settings.PickerOptions().TileFlow; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestTileFlowRejectsUnknownValue(t *testing.T) {
	_, err := load(t, "[settings]\ntile_flow=\"x\"\n")
	want := `tile_flow: unknown flow "x" (want strips, columns or packed-columns)`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want it to contain %s", err, want)
	}
}

func TestPickerHighlightDefaultsToUnderlineAndAcceptsEveryStyle(t *testing.T) {
	cfg, err := load(t, "")
	if err != nil || cfg.Settings.PickerHighlight != "underline" || cfg.Settings.PickerOptions().Highlight != settings.HighlightUnderline {
		t.Fatalf("default = %q, %v", cfg.Settings.PickerHighlight, err)
	}
	for _, v := range settings.HighlightNames() {
		cfg, err := load(t, "[settings]\npicker_highlight=\""+v+"\"\n")
		if err != nil || cfg.Settings.PickerHighlight != v {
			t.Errorf("%s: got %q, %v", v, cfg.Settings.PickerHighlight, err)
			continue
		}
		if got := cfg.Settings.PickerOptions().Highlight.String(); got != v {
			t.Errorf("%s: options carry %q", v, got)
		}
	}
}

func TestPickerHighlightRejectsUnknownStyle(t *testing.T) {
	_, err := load(t, "[settings]\npicker_highlight=\"nonsense\"\n")
	want := `picker_highlight: unknown style "nonsense" (want underline, amber, pill,`
	if err == nil || !strings.Contains(err.Error(), want) || !strings.HasSuffix(err.Error(), ", blackhole or fade)") {
		t.Errorf("err = %v, want it to contain %s and end with \"blackhole or fade)\"", err, want)
	}
}

func TestRemovedMergeKeysAreUnknown(t *testing.T) {
	src := "[[source]]\nname=\"a\"\ntype=\"%s\"\n%s\n"
	cases := map[string]string{
		"source_priority":    "source_priority = [\"gcp\"]\n[[source]]\nname=\"a\"\ntype=\"chef\"\n",
		"environment_var":    fmt.Sprintf(src, "inventory", "paths=[\"x\"]\nenvironment_var=\"e\""),
		"os_var":             fmt.Sprintf(src, "inventory", "paths=[\"x\"]\nos_var=\"o\""),
		"environment_labels": fmt.Sprintf(src, "gcp", "projects=[\"p\"]\nenvironment_labels=[\"env\"]"),
		"os_label":           fmt.Sprintf(src, "gcp", "projects=[\"p\"]\nos_label=\"os\""),
	}
	for key, body := range cases {
		_, err := load(t, body)
		if err == nil || !strings.Contains(err.Error(), "unknown config keys") || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: err = %v", key, err)
		}
	}
}

func TestPickerAutocompleteDefaultsToTrueAndAcceptsFalse(t *testing.T) {
	cfg, err := load(t, "")
	if err != nil || !cfg.Settings.PickerAutocomplete {
		t.Fatalf("default = %v, %v", cfg.Settings.PickerAutocomplete, err)
	}
	cfg, err = load(t, "[settings]\npicker_autocomplete=false\n")
	if err != nil || cfg.Settings.PickerAutocomplete {
		t.Fatalf("false: got %v, %v", cfg.Settings.PickerAutocomplete, err)
	}
}

func TestPickerAutocompleteRejectsANonBoolean(t *testing.T) {
	_, err := load(t, "[settings]\npicker_autocomplete=\"yes\"\n")
	if err == nil || !strings.Contains(err.Error(), "picker_autocomplete") {
		t.Errorf("err = %v, want it to name picker_autocomplete", err)
	}
}

func TestPickerEmptyChoicesDefaultsToDimAndAcceptsItsThreeValues(t *testing.T) {
	cfg, err := load(t, "")
	if err != nil || cfg.Settings.PickerEmptyChoices != "dim" {
		t.Fatalf("default = %q, %v", cfg.Settings.PickerEmptyChoices, err)
	}
	for _, v := range []string{"dim", "hide", "keep"} {
		cfg, err := load(t, "[settings]\npicker_empty_choices=\""+v+"\"\n")
		if err != nil || cfg.Settings.PickerEmptyChoices != v {
			t.Errorf("%s: got %q, %v", v, cfg.Settings.PickerEmptyChoices, err)
		}
	}
}

func TestPickerEmptyChoicesRejectsUnknownValue(t *testing.T) {
	_, err := load(t, "[settings]\npicker_empty_choices=\"fade\"\n")
	want := `picker_empty_choices: unknown mode "fade" (want dim, hide or keep)`
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("err = %v, want suffix %s", err, want)
	}
}

func TestPickerSelectionDefaultsToMarkerAndAcceptsItsFiveValues(t *testing.T) {
	cfg, err := load(t, "")
	if err != nil || cfg.Settings.PickerSelection != "marker" {
		t.Fatalf("default = %q, %v", cfg.Settings.PickerSelection, err)
	}
	for _, v := range []string{"marker", "bar", "focus", "tint", "arrows"} {
		cfg, err := load(t, "[settings]\npicker_selection=\""+v+"\"\n")
		if err != nil || cfg.Settings.PickerSelection != v {
			t.Errorf("%s: got %q, %v", v, cfg.Settings.PickerSelection, err)
		}
	}
}

func TestPickerSelectionRejectsUnknownValue(t *testing.T) {
	_, err := load(t, "[settings]\npicker_selection=\"glow\"\n")
	want := `picker_selection: unknown style "glow" (want marker, bar, focus, tint or arrows)`
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("err = %v, want suffix %s", err, want)
	}
}

func TestPickerOptionsCarryPickerSelection(t *testing.T) {
	for name, want := range map[string]settings.SelectionStyle{
		"marker": settings.SelectionStyleMarker, "bar": settings.SelectionStyleBar, "focus": settings.SelectionStyleFocus,
		"tint": settings.SelectionStyleTint, "arrows": settings.SelectionStyleArrows,
	} {
		cfg, err := load(t, "[settings]\npicker_selection=\""+name+"\"\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Settings.PickerOptions().SelectionStyle; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestPickerOptionsCarryPickerEmptyChoices(t *testing.T) {
	for name, want := range map[string]settings.EmptyChoices{"dim": settings.EmptyChoicesDim, "hide": settings.EmptyChoicesHide, "keep": settings.EmptyChoicesKeep} {
		cfg, err := load(t, "[settings]\npicker_empty_choices=\""+name+"\"\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Settings.PickerOptions().EmptyChoices; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestRemovedChefKeysAreUnknown(t *testing.T) {
	for _, key := range []string{"knife", "config", "chef_server_root"} {
		_, err := load(t, "[[source]]\nname=\"c\"\ntype=\"chef\"\n"+key+"=\"x\"\n")
		if err == nil || !strings.Contains(err.Error(), "unknown config keys") || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: err = %v", key, err)
		}
	}
}

func TestNativeChefKeysBelongToChefOnly(t *testing.T) {
	for _, kv := range []string{"client_name=\"n\"", "client_key=\"k\"", "chef_server_url=\"https://c/organizations/o\"", "ssl_ca_file=\"ca\""} {
		_, err := load(t, "[[source]]\nname=\"a\"\ntype=\"inventory\"\npaths=[\"x\"]\n"+kv+"\n")
		if err == nil || !strings.Contains(err.Error(), "not valid for type") {
			t.Errorf("%s on inventory: err = %v", kv, err)
		}
	}
}

// invT is the Example's inventory Templates, which every inventory Source needs.
func invT() string { return ExampleTemplates("inventory") }
func gcpT() string { return ExampleTemplates("gcp") }
func relT() string { return ExampleTemplates("relbase") }
