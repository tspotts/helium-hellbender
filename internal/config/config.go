// Package config loads the strict TOML configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// ErrNotFound means no config file exists at the resolved path.
var ErrNotFound = errors.New("no config file")

// Example is the minimal config printed when none exists.
const Example = `# hh config (default: ~/.config/hh/config.toml)
[[source]]
name = "static"
type = "inventory"
paths = ["~/inventory/*.ini"]
`

type Settings struct {
	AutoSync   bool     `toml:"auto_sync"`
	StaleAfter Duration `toml:"stale_after"`
	WarnStale  bool     `toml:"warn_stale"`
	RetryAfter Duration `toml:"retry_after"`

	AddressPreference []string `toml:"address_preference"`
	ProbeSSHConfig    bool     `toml:"probe_ssh_config"`

	// PickerLayout is "stacked", "side-by-side" or "auto"; see the Picker's
	// Layouts in GLOSSARY.md.
	PickerLayout string `toml:"picker_layout"`

	// TileFlow is "strips", "columns" or "packed-columns"; see Tile flow in
	// GLOSSARY.md.
	TileFlow string `toml:"tile_flow"`

	// PickerHighlight names how the Picker draws the Highlight; see
	// HighlightStyles.
	PickerHighlight string `toml:"picker_highlight"`

	// PickerAutocomplete turns on Tab completion of Filter terms in the Picker.
	PickerAutocomplete bool `toml:"picker_autocomplete"`

	// PickerEmptyChoices is "dim", "hide" or "keep": how the Completion box
	// shows an Empty Choice; see Empty Choice in GLOSSARY.md.
	PickerEmptyChoices string `toml:"picker_empty_choices"`
}

// HighlightStyles are the valid picker_highlight values, in docs order.
var HighlightStyles = []string{"underline", "amber", "pill", "orchid", "cyan", "sunset", "aurora", "ocean", "ember", "shimmer", "rainbow", "tide", "borealis", "lava", "pulse", "scanner", "sparkle", "matrix", "fire", "disco", "heartbeat", "glitch", "neon", "comet", "frost", "wave", "plasma", "lightning", "candle", "stardust", "ripple", "barber", "marquee", "synthwave", "toxic", "gilded", "cursor"}

// EmptyChoiceModes are the valid picker_empty_choices values, in the order of the picker.EmptyChoices constants.
var EmptyChoiceModes = []string{"dim", "hide", "keep"}

// TileFlows are the valid tile_flow values, in the order of the picker.TileFlow constants.
var TileFlows = []string{"strips", "columns", "packed-columns"}

// PickerOptions resolves the enum settings the Picker takes. Load has already
// validated them, so a name that does not parse falls back to its default.
func (s Settings) PickerOptions() settings.PickerOptions {
	layout, err := settings.ParseLayout(s.PickerLayout)
	if err != nil {
		layout = settings.DefaultLayout
	}
	return settings.PickerOptions{Layout: layout}
}

// wantList joins names as "a, b or c" for an error message.
func wantList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// Source is one configured [[source]] entry. Fields are the union across
// Source types (inventory, gcp, chef); Load rejects keys that do not belong to
// the Source's type.
type Source struct {
	Name       string   `toml:"name"`
	Type       string   `toml:"type"`
	StaleAfter Duration `toml:"stale_after"`
	Paths      []string `toml:"paths"`
	// ExcludeHosts is the Source's Exclusion: case-insensitive, unanchored
	// regexes; an Observation whose name matches one is dropped during Sync.
	// Valid on every Source type.
	ExcludeHosts []string `toml:"exclude_hosts"`

	// gcp
	Projects      []string `toml:"projects"`
	Folders       []string `toml:"folders"`
	Organizations []string `toml:"organizations"`
	Include       []string `toml:"include"`
	Exclude       []string `toml:"exclude"`
	QuotaProject  string   `toml:"quota_project"`
	Workers       int      `toml:"workers"`

	// chef
	Profile string `toml:"profile"`
	Config  string `toml:"config"`
	Knife   string `toml:"knife"`
	Query   string `toml:"query"`
}

type Config struct {
	Settings Settings `toml:"settings"`
	Sources  []Source `toml:"source"`
}

// Duration is a TOML string such as "12h".
type Duration struct {
	time.Duration
	Set bool
}

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return err
	}
	d.Duration, d.Set = v, true
	return nil
}

// DefaultPath resolves the config path: flag, then HH_CONFIG, then XDG.
func DefaultPath(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if v := os.Getenv("HH_CONFIG"); v != "" {
		return v
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "hh", "config.toml")
}

// Load reads and validates the config at path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	cfg := &Config{Settings: Settings{
		StaleAfter:      Duration{Duration: 12 * time.Hour},
		WarnStale:       true,
		RetryAfter:      Duration{Duration: time.Hour},
		ProbeSSHConfig:  true,
		PickerLayout:    settings.DefaultLayout.String(),
		TileFlow:        "strips",
		PickerHighlight: "underline",

		PickerAutocomplete: true,
		PickerEmptyChoices: "dim",
	}}
	md, err := toml.Decode(string(data), cfg)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("%s: unknown config keys: %s", path, strings.Join(keys, ", "))
	}
	for _, k := range cfg.Settings.AddressPreference {
		switch k {
		case "ansible_host", "internal", "external", "name":
		default:
			return nil, fmt.Errorf("%s: address_preference: unknown address kind %q (want ansible_host, internal, external or name)", path, k)
		}
	}
	if _, err := settings.ParseLayout(cfg.Settings.PickerLayout); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if !slices.Contains(TileFlows, cfg.Settings.TileFlow) {
		return nil, fmt.Errorf("%s: tile_flow: unknown flow %q (want %s)", path, cfg.Settings.TileFlow, wantList(TileFlows))
	}
	if !slices.Contains(HighlightStyles, cfg.Settings.PickerHighlight) {
		return nil, fmt.Errorf("%s: picker_highlight: unknown style %q (want %s)", path, cfg.Settings.PickerHighlight, strings.Join(HighlightStyles, ", "))
	}
	if !slices.Contains(EmptyChoiceModes, cfg.Settings.PickerEmptyChoices) {
		return nil, fmt.Errorf("%s: picker_empty_choices: unknown value %q (want %s)", path, cfg.Settings.PickerEmptyChoices, wantList(EmptyChoiceModes))
	}
	seen := map[string]bool{}
	for i, s := range cfg.Sources {
		if s.Name == "" {
			return nil, fmt.Errorf("%s: source #%d has no name", path, i+1)
		}
		if seen[s.Name] {
			return nil, fmt.Errorf("%s: duplicate source name %q", path, s.Name)
		}
		seen[s.Name] = true
		for _, pat := range s.ExcludeHosts {
			if _, err := regexp.Compile("(?i)" + pat); err != nil {
				return nil, fmt.Errorf("%s: source %q: exclude_hosts: bad regex %q: %w", path, s.Name, pat, err)
			}
		}
		if bad := foreignKeys(s); len(bad) > 0 {
			return nil, fmt.Errorf("%s: source %q: %s not valid for type %q", path, s.Name, strings.Join(bad, ", "), s.Type)
		}
		switch s.Type {
		case "inventory":
			if len(s.Paths) == 0 {
				return nil, fmt.Errorf("%s: source %q: paths is required", path, s.Name)
			}
		case "gcp":
			if err := validateGCP(s); err != nil {
				return nil, fmt.Errorf("%s: source %q: %w", path, s.Name, err)
			}
		case "chef":
		default:
			return nil, fmt.Errorf("%s: source %q: unsupported type %q", path, s.Name, s.Type)
		}
	}
	return cfg, nil
}

// foreignKeys lists the keys set on s that belong to a different Source type.
func foreignKeys(s Source) []string {
	set := map[string][]string{}
	add := func(typ string, isSet bool, key string) {
		if isSet {
			set[typ] = append(set[typ], key)
		}
	}
	add("inventory", len(s.Paths) > 0, "paths")
	add("gcp", len(s.Projects) > 0, "projects")
	add("gcp", len(s.Folders) > 0, "folders")
	add("gcp", len(s.Organizations) > 0, "organizations")
	add("gcp", len(s.Include) > 0, "include")
	add("gcp", len(s.Exclude) > 0, "exclude")
	add("gcp", s.QuotaProject != "", "quota_project")
	add("gcp", s.Workers != 0, "workers")
	add("chef", s.Profile != "", "profile")
	add("chef", s.Config != "", "config")
	add("chef", s.Knife != "", "knife")
	add("chef", s.Query != "", "query")
	var bad []string
	for _, typ := range []string{"inventory", "gcp", "chef"} {
		if typ != s.Type {
			bad = append(bad, set[typ]...)
		}
	}
	return bad
}

func validateGCP(s Source) error {
	if len(s.Projects) == 0 && len(s.Folders) == 0 && len(s.Organizations) == 0 {
		return errors.New("one of projects, folders or organizations is required")
	}
	if s.Workers < 0 {
		return errors.New("workers must not be negative")
	}
	for _, g := range append(append([]string{}, s.Include...), s.Exclude...) {
		if _, err := path.Match(g, ""); err != nil {
			return fmt.Errorf("bad glob %q: %w", g, err)
		}
	}
	return nil
}
