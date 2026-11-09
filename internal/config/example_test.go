package config

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The Example's convention: a line that starts "#" directly followed by a
// non-space is a config line commented out; "# " starts prose. uncomment
// turns the first kind back into config and leaves the prose alone.
var commentedConfig = regexp.MustCompile(`^#(\S)`)

func uncomment(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = commentedConfig.ReplaceAllString(l, "$1")
	}
	return strings.Join(lines, "\n")
}

// tomlKeys is every toml key of the struct type of v.
func tomlKeys(v any) []string {
	var keys []string
	t := reflect.TypeOf(v)
	for i := 0; i < t.NumField(); i++ {
		if k := t.Field(i).Tag.Get("toml"); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

func TestExampleLoadsAsShipped(t *testing.T) {
	cfg, err := load(t, Example)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) == 0 {
		t.Error("the Example has no live Source, so a copy of it would sync nothing")
	}
}

// A copy of the Example that uncomments every setting must behave like one
// that sets none: each commented value is the Setting's default. The one
// Setting with no default, address_preference, shows a sample order instead.
func TestExampleSettingsAreTheDefaults(t *testing.T) {
	_, settingsText, _ := strings.Cut(Example, "[settings]")
	settingsText, _, _ = strings.Cut(settingsText, "[[source]]")
	got, err := load(t, "[settings]"+uncomment(settingsText))
	if err != nil {
		t.Fatal(err)
	}
	want, err := load(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Settings.AddressPreference) == 0 {
		t.Error("address_preference is not shown")
	}
	g, w := got.Settings, want.Settings
	g.AddressPreference = nil
	g.StaleAfter.Set, g.RetryAfter.Set = false, false
	if !reflect.DeepEqual(g, w) {
		t.Errorf("uncommented settings = %+v, defaults = %+v", g, w)
	}
}

// Every commented [[source]] block is valid on its own once uncommented.
func TestExampleSourceBlocksLoad(t *testing.T) {
	blocks := strings.Split(uncomment(Example), "[[source]]")[1:]
	if len(blocks) < 5 {
		t.Fatalf("got %d [[source]] blocks, want one live and a block each for gcp, chef (explicit and profile) and relbase", len(blocks))
	}
	seen := map[string]bool{}
	for _, b := range blocks {
		cfg, err := load(t, "[[source]]"+b)
		if err != nil {
			t.Errorf("block %q: %v", b, err)
			continue
		}
		seen[cfg.Sources[0].Type] = true
	}
	for _, typ := range []string{"inventory", "gcp", "chef", "relbase"} {
		if !seen[typ] {
			t.Errorf("no example [[source]] of type %q", typ)
		}
	}
}

// Adding a toml key to Settings or Source fails here until the Example shows it.
func TestExampleShowsEveryKey(t *testing.T) {
	text := uncomment(Example)
	for _, k := range append(tomlKeys(Settings{}), tomlKeys(Source{})...) {
		// A key shows as `key =`, as [source.key] for a table or, for a list of
		// tables, as [[source.key]].
		if !regexp.MustCompile(`(?m)^(` + k + ` *=|\[\[?source\.` + k + `\]\]?)`).MatchString(text) {
			t.Errorf("the Example never shows %q", k)
		}
	}
}

// ADR 0008: the Example config lists inventory, chef, relbase, gcp, and
// SourceTypes (what `hh example-config` accepts) names them in that order.
func TestExampleSourceOrderFollowsADR0008(t *testing.T) {
	var got []string
	for _, s := range ExampleSources() {
		if !slices.Contains(got, s.Type) {
			got = append(got, s.Type)
		}
	}
	want := []string{"inventory", "chef", "relbase", "gcp"}
	if !slices.Equal(got, want) {
		t.Errorf("Example entry order = %v, want %v", got, want)
	}
	if !slices.Equal(SourceTypes, want) {
		t.Errorf("SourceTypes = %v, want %v", SourceTypes, want)
	}
}

// The Example lists the Picker settings in the order of the Theme modal's rows.
func TestExamplePickerSettingsFollowThemeOrder(t *testing.T) {
	want := []string{"tile_flow", "picker_layout", "picker_selection", "picker_highlight",
		"picker_autocomplete", "picker_empty_choices"}
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^#(tile_flow|picker_\w+) =`).FindAllStringSubmatch(Example, -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("Example picker settings = %v, want %v", got, want)
	}
}
