// Package config loads the strict TOML configuration.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// ErrNotFound means no config file exists at the resolved path.
var ErrNotFound = errors.New("no config file")

// Example is the sample config: every Setting at its default and every Source
// key, commented out, with a live inventory Source. `hh example-config` prints
// it; example_test.go keeps it in step with Settings and Source.
//
//go:embed config.example.toml
var Example string

// Settings are the [settings] table of the config file.
type Settings struct {
	AutoSync   bool     `toml:"auto_sync"`
	StaleAfter Duration `toml:"stale_after"`
	WarnStale  bool     `toml:"warn_stale"`
	RetryAfter Duration `toml:"retry_after"`

	AddressPreference []string `toml:"address_preference"`
	ProbeSSHConfig    bool     `toml:"probe_ssh_config"`

	// ExecConfirm makes `hh exec` ask before it runs; see ADR 0020.
	ExecConfirm bool `toml:"exec_confirm"`

	// PickerLayout is "stacked", "side-by-side" or "auto"; see the Picker's
	// Layouts in GLOSSARY.md.
	PickerLayout string `toml:"picker_layout"`

	// TileFlow is "strips", "columns" or "packed-columns"; see Tile flow in
	// GLOSSARY.md.
	TileFlow string `toml:"tile_flow"`

	// PickerHighlight names how the Picker draws the Highlight; see
	// settings.HighlightNames.
	PickerHighlight string `toml:"picker_highlight"`

	// PickerAutocomplete turns on Tab completion of Filter terms in the Picker.
	PickerAutocomplete bool `toml:"picker_autocomplete"`

	// PickerEmptyChoices is "dim", "hide" or "keep": how the Completion box
	// shows an Empty Choice; see Empty Choice in GLOSSARY.md.
	PickerEmptyChoices string `toml:"picker_empty_choices"`

	// PickerSelection is "marker", "bar", "focus", "tint" or "arrows": how the
	// Host list draws the Selection; see settings.SelectionStyleNames.
	PickerSelection string `toml:"picker_selection"`
}

// PickerOptions resolves the enum settings the Picker takes. Load has already
// validated them, and each Parse returns its default alongside an error, so a
// name that does not parse falls back to its default.
func (s Settings) PickerOptions() settings.PickerOptions {
	layout, _ := settings.ParseLayout(s.PickerLayout)
	flow, _ := settings.ParseTileFlow(s.TileFlow)
	highlight, _ := settings.ParseHighlight(s.PickerHighlight)
	empty, _ := settings.ParseEmptyChoices(s.PickerEmptyChoices)
	selection, _ := settings.ParseSelectionStyle(s.PickerSelection)
	return settings.PickerOptions{Layout: layout, TileFlow: flow, Highlight: highlight, EmptyChoices: empty, SelectionStyle: selection}
}

// Source is one configured [[source]] entry. Fields are the union across
// Source types (inventory, gcp, chef, relbase); Load rejects keys that do not
// belong to the Source's type (see typedKeys).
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
	// InventoryPackages turns on the Software inventory and names the packages
	// kept from it: package-name globs (ADR 0016). Unset, OS Config is not called.
	InventoryPackages []string `toml:"inventory_packages"`

	// chef
	// Explicit credentials (all three together) or a ~/.chef/credentials
	// Profile; see chef.ResolveCredentials.
	ClientName    string `toml:"client_name"`
	ClientKey     string `toml:"client_key"`
	ChefServerURL string `toml:"chef_server_url"`
	Profile       string `toml:"profile"`
	SSLCAFile     string `toml:"ssl_ca_file"`

	// chef and relbase: what narrows the Source. A Chef search query, or a
	// raw query string (no leading "?") appended to a relbase url.
	Query string `toml:"query"`

	// relbase
	URL string `toml:"url"` // the complete /mysqld endpoint

	// Templates (see Template in GLOSSARY.md). There are no built-in
	// defaults: a Source on the engine must write each required one. Valid
	// on inventory, gcp and relbase until the other Source types move to the engine.
	HostName string    `toml:"host_name"`
	Keys     *[]string `toml:"keys"` // nil: not written; an empty list is allowed
	Tile     *string   `toml:"tile"` // nil: not written; an empty string is allowed

	// Fields are the Request fields (see GLOSSARY.md): a list of instance
	// fields on gcp, a list of node paths on chef. It is decoded as written so
	// that Load can say what is wrong with it; GCPFields and ChefFields read
	// it once Load has accepted it.
	Fields any `toml:"fields"`
}

// GCPFields is a gcp Source's Request fields, the optional `fields` list.
func (s Source) GCPFields() []string {
	var out []string
	if l, ok := s.Fields.([]any); ok {
		for _, f := range l {
			if str, ok := f.(string); ok {
				out = append(out, str)
			}
		}
	}
	return out
}

// validateGCPFields checks the optional fields list: a non-empty list of
// distinct, non-empty strings.
func validateGCPFields(s Source) error {
	if s.Fields == nil {
		return nil
	}
	l, ok := s.Fields.([]any)
	if !ok {
		return errors.New("fields must be a list of strings")
	}
	if len(l) == 0 {
		return errors.New("fields must not be empty (leave it out to fetch whole instances)")
	}
	seen := map[string]bool{}
	for i, f := range l {
		str, ok := f.(string)
		if !ok || strings.TrimSpace(str) == "" {
			return fmt.Errorf("fields[%d] must be a non-empty string", i)
		}
		if seen[str] {
			return fmt.Errorf("fields: %q is listed twice", str)
		}
		seen[str] = true
	}
	return nil
}

// validateInventoryPackages checks the optional inventory_packages list: a
// non-empty list of non-empty, well-formed package-name globs.
func validateInventoryPackages(s Source) error {
	if s.InventoryPackages == nil {
		return nil
	}
	if len(s.InventoryPackages) == 0 {
		return errors.New("inventory_packages must not be empty (leave it out to skip the Software inventory)")
	}
	for i, g := range s.InventoryPackages {
		if strings.TrimSpace(g) == "" {
			return fmt.Errorf("inventory_packages[%d] must be a non-empty glob", i)
		}
		if _, err := path.Match(g, ""); err != nil {
			return fmt.Errorf("inventory_packages: bad glob %q: %w", g, err)
		}
	}
	return nil
}

// ChefFields is a chef Source's `fields` list as result names to paths: each
// entry is a path split on ".", and its result name is the entry with each "."
// written "_" ("gce.instance.zone" is read as .gce_instance_zone). It is nil
// unless Load accepted the list.
func (s Source) ChefFields() map[string][]string {
	l, ok := s.Fields.([]any)
	if !ok {
		return nil
	}
	out := make(map[string][]string, len(l))
	for _, f := range l {
		str, ok := f.(string)
		if !ok {
			return nil
		}
		path, err := chefPath(str)
		if err != nil {
			return nil
		}
		out[chefResultName(str)] = path
	}
	return out
}

// chefResultName is the name a Template reads a Chef field by.
func chefResultName(path string) string { return strings.ReplaceAll(path, ".", "_") }

// chefPath is one `fields` entry as path elements, split on ".". An empty path
// or an empty element is an error.
func chefPath(p string) ([]string, error) {
	if p == "" {
		return nil, errors.New("empty path")
	}
	path := strings.Split(p, ".")
	for i, e := range path {
		if e == "" {
			return nil, fmt.Errorf("empty element %d in the path", i+1)
		}
	}
	return path, nil
}

// resultName is what a Chef result name must be, so a Template can say .name.
var resultName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// validateChefFields checks a Chef Source's `fields`: a non-empty list of
// distinct paths whose result names are plain identifiers.
func validateChefFields(s Source) error {
	if s.Fields == nil {
		return errors.New("fields is required: a list of paths into the node, such as the Example config's (hh example-config)")
	}
	l, ok := s.Fields.([]any)
	if !ok {
		return errors.New("fields must be a list of paths for a chef Source")
	}
	if len(l) == 0 {
		return errors.New("fields is empty: write at least one path")
	}
	seen := map[string]string{} // result name to the path that gave it
	for i, f := range l {
		str, ok := f.(string)
		if !ok {
			return fmt.Errorf("fields[%d] must be a string", i)
		}
		if _, err := chefPath(str); err != nil {
			return fmt.Errorf("fields[%d] %q: %w", i, str, err)
		}
		name := chefResultName(str)
		if !resultName.MatchString(name) {
			return fmt.Errorf("fields[%d] %q: result name %q is not a plain identifier (letters, digits and _, not starting with a digit)", i, str, name)
		}
		if prev, dup := seen[name]; dup {
			return fmt.Errorf("fields: %q and %q both give the result name %q", prev, str, name)
		}
		seen[name] = str
	}
	return nil
}

// TemplateSpec is the Source's Templates in the form the engine compiles.
func (s Source) TemplateSpec() engine.Spec {
	spec := engine.Spec{HostName: s.HostName}
	if s.Keys != nil {
		spec.Keys = *s.Keys
	}
	if s.Tile != nil {
		spec.Tile = *s.Tile
	}
	return spec
}

// validateTemplates checks a Source's Templates: the required ones are there
// and every one parses and calls only functions that exist.
func validateTemplates(s Source) error {
	const hint = "; write one, or start from the Example config (hh example-config)"
	if strings.TrimSpace(s.HostName) == "" {
		return errors.New("host_name is required" + hint)
	}
	if s.Keys == nil {
		return errors.New("keys is required (write keys = [] for none)" + hint)
	}
	if s.Tile == nil {
		return errors.New("tile is required (write tile = \"\" for none)" + hint)
	}
	_, err := engine.New(s.TemplateSpec())
	return err
}

// Config is the parsed config file: the settings and the Sources.
type Config struct {
	Settings Settings `toml:"settings"`
	Sources  []Source `toml:"source"`
}

// Duration is a TOML string such as "12h".
type Duration struct {
	time.Duration
	Set bool
}

// UnmarshalText parses a Go duration string and marks the Duration as set.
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
		ExecConfirm:     true,
		PickerLayout:    settings.DefaultLayout.String(),
		TileFlow:        settings.DefaultTileFlow.String(),
		PickerHighlight: settings.DefaultHighlight.String(),

		PickerAutocomplete: true,
		PickerEmptyChoices: settings.DefaultEmptyChoices.String(),
		PickerSelection:    settings.DefaultSelectionStyle.String(),
	}}
	md, err := toml.Decode(string(data), cfg)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	un := md.Undecoded()
	if len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("%s: unknown config keys: %s", path, strings.Join(keys, ", "))
	}
	if err := validateAddressPreference(cfg.Settings.AddressPreference); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := settings.ParseLayout(cfg.Settings.PickerLayout); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := settings.ParseTileFlow(cfg.Settings.TileFlow); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := settings.ParseHighlight(cfg.Settings.PickerHighlight); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := settings.ParseEmptyChoices(cfg.Settings.PickerEmptyChoices); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := settings.ParseSelectionStyle(cfg.Settings.PickerSelection); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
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
			if err := validateTemplates(s); err != nil {
				return nil, fmt.Errorf("%s: source %q: %w", path, s.Name, err)
			}
		case "gcp":
			if err := validateGCP(s); err != nil {
				return nil, fmt.Errorf("%s: source %q: %w", path, s.Name, err)
			}
		case "chef":
			if err := validateTemplates(s); err != nil {
				return nil, fmt.Errorf("%s: source %q: %w", path, s.Name, err)
			}
			if err := validateChefFields(s); err != nil {
				return nil, fmt.Errorf("%s: source %q: %w", path, s.Name, err)
			}
		case "relbase":
			if err := validateRelbase(s); err != nil {
				return nil, fmt.Errorf("%s: source %q: %w", path, s.Name, err)
			}
			if err := validateTemplates(s); err != nil {
				return nil, fmt.Errorf("%s: source %q: %w", path, s.Name, err)
			}
		default:
			return nil, fmt.Errorf("%s: source %q: unsupported type %q", path, s.Name, s.Type)
		}
	}
	return cfg, nil
}

// typedKeys is every config key that belongs to particular Source types: how
// to tell it is set, and the types it is valid on. Keys valid on every type
// (name, type, stale_after, exclude_hosts) are not listed. Adding a key, or
// allowing one on another type, is one entry here.
var typedKeys = []struct {
	key   string
	set   func(Source) bool
	types []string
}{
	{"paths", func(s Source) bool { return len(s.Paths) > 0 }, []string{"inventory"}},
	{"projects", func(s Source) bool { return len(s.Projects) > 0 }, []string{"gcp"}},
	{"folders", func(s Source) bool { return len(s.Folders) > 0 }, []string{"gcp"}},
	{"organizations", func(s Source) bool { return len(s.Organizations) > 0 }, []string{"gcp"}},
	{"include", func(s Source) bool { return len(s.Include) > 0 }, []string{"gcp"}},
	{"exclude", func(s Source) bool { return len(s.Exclude) > 0 }, []string{"gcp"}},
	{"quota_project", func(s Source) bool { return s.QuotaProject != "" }, []string{"gcp"}},
	{"workers", func(s Source) bool { return s.Workers != 0 }, []string{"gcp"}},
	{"inventory_packages", func(s Source) bool { return s.InventoryPackages != nil }, []string{"gcp"}},
	{"profile", func(s Source) bool { return s.Profile != "" }, []string{"chef"}},
	{"client_name", func(s Source) bool { return s.ClientName != "" }, []string{"chef"}},
	{"client_key", func(s Source) bool { return s.ClientKey != "" }, []string{"chef"}},
	{"chef_server_url", func(s Source) bool { return s.ChefServerURL != "" }, []string{"chef"}},
	{"ssl_ca_file", func(s Source) bool { return s.SSLCAFile != "" }, []string{"chef"}},
	{"query", func(s Source) bool { return s.Query != "" }, []string{"chef", "relbase"}},
	{"url", func(s Source) bool { return s.URL != "" }, []string{"relbase"}},
	{"host_name", func(s Source) bool { return s.HostName != "" }, []string{"inventory", "gcp", "relbase", "chef"}},
	{"keys", func(s Source) bool { return s.Keys != nil }, []string{"inventory", "gcp", "relbase", "chef"}},
	{"tile", func(s Source) bool { return s.Tile != nil }, []string{"inventory", "gcp", "relbase", "chef"}},
	{"fields", func(s Source) bool { return s.Fields != nil }, []string{"gcp", "chef"}},
}

// foreignKeys lists the keys set on s that are not valid on its Source type.
func foreignKeys(s Source) []string {
	var bad []string
	for _, k := range typedKeys {
		if k.set(s) && !slices.Contains(k.types, s.Type) {
			bad = append(bad, k.key)
		}
	}
	return bad
}

// validateRelbase checks that url is the complete /mysqld endpoint: absolute,
// http(s), and a path ending in /mysqld with no trailing slash. Any query
// string is ignored by the path rule. Other Relbase endpoints return other
// shapes, so a bare base URL is rejected here rather than failing at Sync.
// Narrowing has one place: a url with its own query string and a query
// together are rejected, so nothing is merged silently.
func validateRelbase(s Source) error {
	if s.URL == "" {
		return errors.New("url is required")
	}
	u, err := url.Parse(s.URL)
	if err != nil {
		return fmt.Errorf("url %q: %w", s.URL, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("url %q must be an absolute http(s) URL", s.URL)
	}
	if !strings.HasSuffix(u.Path, "/mysqld") {
		return fmt.Errorf("url %q must be the complete /mysqld endpoint (.../mysqld, no trailing slash)", s.URL)
	}
	if u.RawQuery != "" && strings.TrimSpace(s.Query) != "" {
		return fmt.Errorf("url %q already has a query string; set query or put it in url, not both", s.URL)
	}
	return nil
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
	if err := validateGCPFields(s); err != nil {
		return err
	}
	if err := validateInventoryPackages(s); err != nil {
		return err
	}
	return validateTemplates(s)
}
