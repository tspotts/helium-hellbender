package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// Overrides are the Setting flags of one run, in the order given. Applying
// them replaces the config file's values; a later flag for the same Setting
// wins. The zero value overrides nothing.
type Overrides struct {
	items []override
}

// override is one parsed flag: how to write it back as an argument, and what
// it does to a Settings.
type override struct {
	arg   string
	apply func(*Settings)
}

// overrideFlag describes the flag for one Setting. A bool flag has no value
// and a --no- form; every other flag takes one. parse validates a value
// exactly as Load validates the config key and returns what applying it does.
type overrideFlag struct {
	name   string // kebab-case Setting key, without the leading "--"
	isBool bool
	parse  func(value string) (func(*Settings), error)
}

var overrideFlags = []overrideFlag{
	boolFlag("auto-sync", func(s *Settings, v bool) { s.AutoSync = v }),
	durationFlag("stale-after", func(s *Settings, d Duration) { s.StaleAfter = d }),
	durationFlag("retry-after", func(s *Settings, d Duration) { s.RetryAfter = d }),
	boolFlag("warn-stale", func(s *Settings, v bool) { s.WarnStale = v }),
	{name: "address-preference", parse: func(v string) (func(*Settings), error) {
		var kinds []string // empty is the default order, as in the config file
		if v != "" {
			kinds = strings.Split(v, ",")
		}
		if err := validateAddressPreference(kinds); err != nil {
			return nil, err
		}
		return func(s *Settings) { s.AddressPreference = kinds }, nil
	}},
	boolFlag("probe-ssh-config", func(s *Settings, v bool) { s.ProbeSSHConfig = v }),
	enumFlag("picker-layout", discard(settings.ParseLayout),
		func(s *Settings, v string) { s.PickerLayout = v }),
	enumFlag("tile-flow", discard(settings.ParseTileFlow),
		func(s *Settings, v string) { s.TileFlow = v }),
	enumFlag("picker-highlight", discard(settings.ParseHighlight),
		func(s *Settings, v string) { s.PickerHighlight = v }),
	boolFlag("picker-autocomplete", func(s *Settings, v bool) { s.PickerAutocomplete = v }),
	enumFlag("picker-empty-choices", discard(settings.ParseEmptyChoices),
		func(s *Settings, v string) { s.PickerEmptyChoices = v }),
}

func boolFlag(name string, set func(*Settings, bool)) overrideFlag {
	return overrideFlag{name: name, isBool: true, parse: func(v string) (func(*Settings), error) {
		return func(s *Settings) { set(s, v == "true") }, nil
	}}
}

func durationFlag(name string, set func(*Settings, Duration)) overrideFlag {
	return overrideFlag{name: name, parse: func(v string) (func(*Settings), error) {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("--%s: %w", name, err)
		}
		return func(s *Settings) { set(s, Duration{Duration: d, Set: true}) }, nil
	}}
}

// discard adapts an enum's Parse function to the check an enumFlag needs: only
// whether the name is valid.
func discard[T any](parse func(string) (T, error)) func(string) error {
	return func(v string) error { _, err := parse(v); return err }
}

func enumFlag(name string, check func(string) error, set func(*Settings, string)) overrideFlag {
	return overrideFlag{name: name, parse: func(v string) (func(*Settings), error) {
		if err := check(v); err != nil {
			return nil, err
		}
		return func(s *Settings) { set(s, v) }, nil
	}}
}

// ParseOverrides splits the Setting flags out of args, wherever they stand
// among the other arguments, and returns the rest in order. Flags that are
// not Setting flags stay in rest for the command to judge. Scanning stops at
// "--" (ssh passthrough) and at the hidden "__complete", whose arguments are
// words being completed.
func ParseOverrides(args []string) (Overrides, []string, error) {
	var ov Overrides
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || arg == "__complete" {
			rest = append(rest, args[i:]...)
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		f, negated := lookupOverrideFlag(name)
		if !strings.HasPrefix(arg, "--") || f == nil {
			rest = append(rest, arg)
			continue
		}
		if f.isBool {
			if hasValue {
				return Overrides{}, nil, fmt.Errorf("%s takes no value; use --%s or --no-%s", arg, f.name, f.name)
			}
			value = fmt.Sprint(!negated)
		} else if !hasValue {
			if i+1 >= len(args) {
				return Overrides{}, nil, fmt.Errorf("--%s needs a value", f.name)
			}
			i++
			value = args[i]
		}
		apply, err := f.parse(value)
		if err != nil {
			return Overrides{}, nil, err
		}
		ov.items = append(ov.items, override{arg: f.spelling(negated, value), apply: apply})
	}
	return ov, rest, nil
}

// lookupOverrideFlag finds the flag a name (without "--") belongs to. negated
// is true for the --no- form of a bool flag.
func lookupOverrideFlag(name string) (f *overrideFlag, negated bool) {
	for i := range overrideFlags {
		if overrideFlags[i].name == name {
			return &overrideFlags[i], false
		}
		if overrideFlags[i].isBool && "no-"+overrideFlags[i].name == name {
			return &overrideFlags[i], true
		}
	}
	return nil, false
}

// OverrideTakesValue reports whether arg is a Setting flag written without its
// value (`--stale-after`, not `--stale-after=1h`), so the next argument is
// that value.
func OverrideTakesValue(arg string) bool {
	f, _ := lookupOverrideFlag(strings.TrimPrefix(arg, "--"))
	return strings.HasPrefix(arg, "--") && f != nil && !f.isBool
}

// spelling writes the flag back as an argument in its canonical form.
func (f overrideFlag) spelling(negated bool, value string) string {
	switch {
	case f.isBool && negated:
		return "--no-" + f.name
	case f.isBool:
		return "--" + f.name
	}
	return "--" + f.name + "=" + value
}

// Apply replaces the Settings the flags name, in the order given.
func (o Overrides) Apply(s *Settings) {
	for _, it := range o.items {
		it.apply(s)
	}
}

// Args are the flags as arguments, to start a child process with the same
// Overrides.
func (o Overrides) Args() []string {
	var args []string
	for _, it := range o.items {
		args = append(args, it.arg)
	}
	return args
}

// validateAddressPreference checks each kind of an address_preference list.
func validateAddressPreference(kinds []string) error {
	for _, k := range kinds {
		switch k {
		case "ansible_host", "internal", "external", "name":
		default:
			return fmt.Errorf("address_preference: unknown address kind %q (want ansible_host, internal, external or name)", k)
		}
	}
	return nil
}
