package cli

import (
	"fmt"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
)

// cmdVersion runs `hh version`: the build facts, headed by the Wordmark when
// stdout is a terminal.
func (a *app) cmdVersion(args []string, info buildinfo.Info) int {
	if len(args) > 0 {
		if isFlag(args[0]) {
			return a.usage(fmt.Sprintf("version: unknown flag %q", args[0]))
		}
		return a.usage(fmt.Sprintf("version: unexpected argument %q", args[0]))
	}
	fmt.Fprint(a.out, info.Block(isTerminal(a.out)))
	return ExitOK
}
