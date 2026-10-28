package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// overridesBase is a Settings whose every field a flag can move: the opposite
// of what each flag sets, so an unapplied Override shows up as a diff.
func overridesBase() Settings {
	return Settings{
		AutoSync:           false,
		StaleAfter:         Duration{Duration: 12 * time.Hour},
		WarnStale:          true,
		RetryAfter:         Duration{Duration: time.Hour},
		AddressPreference:  []string{"name"},
		ProbeSSHConfig:     true,
		PickerLayout:       "stacked",
		TileFlow:           "strips",
		PickerHighlight:    "underline",
		PickerAutocomplete: true,
		PickerEmptyChoices: "dim",
	}
}

func TestOverridesReplaceSettings(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want func(*Settings)
	}{
		{"bool flag", []string{"--auto-sync"}, func(s *Settings) { s.AutoSync = true }},
		{"no- form", []string{"--no-warn-stale"}, func(s *Settings) { s.WarnStale = false }},
		{"no- probe_ssh_config", []string{"--no-probe-ssh-config"}, func(s *Settings) { s.ProbeSSHConfig = false }},
		{"no- picker_autocomplete", []string{"--no-picker-autocomplete"}, func(s *Settings) { s.PickerAutocomplete = false }},
		{"duration, space form", []string{"--stale-after", "1h"}, func(s *Settings) { s.StaleAfter = Duration{Duration: time.Hour, Set: true} }},
		{"duration, equals form", []string{"--retry-after=5m"}, func(s *Settings) { s.RetryAfter = Duration{Duration: 5 * time.Minute, Set: true} }},
		{"address list", []string{"--address-preference", "internal,name"}, func(s *Settings) { s.AddressPreference = []string{"internal", "name"} }},
		{"empty address list clears the file's", []string{"--address-preference="}, func(s *Settings) { s.AddressPreference = nil }},
		{"layout", []string{"--picker-layout=side-by-side"}, func(s *Settings) { s.PickerLayout = "side-by-side" }},
		{"tile flow", []string{"--tile-flow", "packed-columns"}, func(s *Settings) { s.TileFlow = "packed-columns" }},
		{"highlight", []string{"--picker-highlight=sunset"}, func(s *Settings) { s.PickerHighlight = "sunset" }},
		{"empty choices", []string{"--picker-empty-choices", "hide"}, func(s *Settings) { s.PickerEmptyChoices = "hide" }},
		{"selection", []string{"--picker-selection", "tint"}, func(s *Settings) { s.PickerSelection = "tint" }},
		{"later flag wins", []string{"--auto-sync", "--no-auto-sync"}, func(s *Settings) { s.AutoSync = false }},
		{"no flags", nil, func(*Settings) {}},
	}
	for _, c := range cases {
		ov, rest, err := ParseOverrides(c.args)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(rest) != 0 {
			t.Errorf("%s: rest = %q, want none", c.name, rest)
		}
		got := overridesBase()
		ov.Apply(&got)
		want := overridesBase()
		c.want(&want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: settings = %+v, want %+v", c.name, got, want)
		}
	}
}

func TestOverridesLeaveOtherArgsInOrder(t *testing.T) {
	cases := []struct {
		name string
		args []string
		rest []string
	}{
		{"before and after the subcommand",
			[]string{"--picker-layout=auto", "search", "--no-warn-stale", "web"},
			[]string{"search", "web"}},
		{"unknown flags are not ours",
			[]string{"--bogus", "--auto-sync"},
			[]string{"--bogus"}},
		{"-- ends the scan",
			[]string{"web", "--", "--auto-sync"},
			[]string{"web", "--", "--auto-sync"}},
	}
	for _, c := range cases {
		_, rest, err := ParseOverrides(c.args)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !reflect.DeepEqual(rest, c.rest) {
			t.Errorf("%s: rest = %q, want %q", c.name, rest, c.rest)
		}
	}
}

func TestOverridesArgsIsTheArgvForAChild(t *testing.T) {
	ov, _, err := ParseOverrides([]string{"--stale-after", "1h", "search", "--no-warn-stale", "--address-preference=name,internal"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--stale-after=1h", "--no-warn-stale", "--address-preference=name,internal"}
	if got := ov.Args(); !reflect.DeepEqual(got, want) {
		t.Errorf("Args() = %q, want %q", got, want)
	}
	if got := (Overrides{}).Args(); len(got) != 0 {
		t.Errorf("zero Overrides Args() = %q, want none", got)
	}
}

// A Setting added to the Settings struct without a flag, or a flag with no
// Setting behind it, fails here.
func TestEverySettingHasAFlagAndBack(t *testing.T) {
	keys := map[string]bool{}
	typ := reflect.TypeOf(Settings{})
	for i := 0; i < typ.NumField(); i++ {
		key := typ.Field(i).Tag.Get("toml")
		keys[key] = true
		if f, _ := lookupOverrideFlag(strings.ReplaceAll(key, "_", "-")); f == nil {
			t.Errorf("setting %q has no flag", key)
		}
	}
	for _, f := range overrideFlags {
		if !keys[strings.ReplaceAll(f.name, "-", "_")] {
			t.Errorf("flag --%s has no setting", f.name)
		}
	}
	if len(keys) != len(overrideFlags) {
		t.Errorf("%d settings but %d flags", len(keys), len(overrideFlags))
	}
}

func TestOverridesRejectBadValuesLikeTheConfigFile(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"enum", []string{"--picker-layout=sideways"}, `picker_layout: unknown layout "sideways" (want stacked, side-by-side or auto)`},
		{"highlight", []string{"--picker-highlight", "plaid"}, `picker_highlight: unknown`},
		{"empty choices", []string{"--picker-empty-choices=some"}, `picker_empty_choices: unknown`},
		{"selection", []string{"--picker-selection=glow"}, `picker_selection: unknown style "glow"`},
		{"tile flow", []string{"--tile-flow=rows"}, `tile_flow: unknown`},
		{"address kind", []string{"--address-preference=internal,bogus"}, `address_preference: unknown address kind "bogus" (want internal, external or name)`},
		{"retired address kind", []string{"--address-preference=ansible_host"}, `address_preference: unknown address kind "ansible_host" (want internal, external or name)`},
		{"duration", []string{"--stale-after=soon"}, `--stale-after`},
		{"missing value", []string{"--stale-after"}, `--stale-after needs a value`},
		{"value on a bool", []string{"--auto-sync=false"}, `--auto-sync`},
		{"value on a no- bool", []string{"--no-auto-sync=true"}, `--no-auto-sync`},
	}
	for _, c := range cases {
		_, _, err := ParseOverrides(c.args)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to contain %q", c.name, err, c.want)
		}
	}
}
