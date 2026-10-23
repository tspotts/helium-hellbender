package cli

import (
	"fmt"

	"github.com/tspotts/helium-hellbender/internal/config"
)

// cmdExampleConfig runs `hh example-config`: it prints the sample config to
// stdout. It needs no config file, so a new user can start one from it.
func (a *app) cmdExampleConfig(args []string) int {
	if len(args) > 0 {
		if isFlag(args[0]) {
			return a.usage(fmt.Sprintf("example-config: unknown flag %q", args[0]))
		}
		return a.usage(fmt.Sprintf("example-config: unexpected argument %q", args[0]))
	}
	fmt.Fprint(a.out, config.Example)
	return ExitOK
}
