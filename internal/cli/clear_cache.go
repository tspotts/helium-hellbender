package cli

import (
	"fmt"

	"github.com/tspotts/helium-hellbender/internal/cache"
)

// cmdClearCache runs `hh clear-cache`. It deletes the Cache database and its
// WAL/SHM files, so every Scope is Due again. It needs no config and does not
// Sync: the next Sync or background Sync refills the Cache.
func (a *app) cmdClearCache(args []string) int {
	if len(args) > 0 {
		if isFlag(args[0]) {
			return a.usage(fmt.Sprintf("clear-cache: unknown flag %q", args[0]))
		}
		return a.usage(fmt.Sprintf("clear-cache: unexpected argument %q", args[0]))
	}

	l, _, code := a.acquireForeground()
	if l == nil {
		return code
	}
	defer l.Release()

	removed, err := cache.Remove(cachePath())
	if err != nil {
		return a.fail(err)
	}
	if !removed {
		fmt.Fprintln(a.out, "No Cache to clear.")
		return ExitOK
	}
	fmt.Fprintln(a.out, "Cache cleared. Run `hh sync` to refill it.")
	return ExitOK
}
