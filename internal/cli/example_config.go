package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/config"
)

// cmdExampleConfig runs `hh example-config [type]`: it prints the Example
// config to stdout, or with a Source type just that type's entry, to append to
// a config. It needs no config file, so a new user can start one from it.
func (a *app) cmdExampleConfig(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.out, config.Example)
		return ExitOK
	}
	if isFlag(args[0]) {
		return a.usage(fmt.Sprintf("example-config: unknown flag %q", args[0]))
	}
	if len(args) > 1 {
		return a.usage(fmt.Sprintf("example-config: unexpected argument %q", args[1]))
	}
	if !slices.Contains(config.SourceTypes, args[0]) {
		return a.usage(fmt.Sprintf("example-config: unknown Source type %q (want %s)", args[0], strings.Join(config.SourceTypes, ", ")))
	}
	fmt.Fprint(a.out, config.ExampleEntry(args[0]))
	return ExitOK
}
