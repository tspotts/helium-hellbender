//go:build !hhtest

package cli

import "time"

// execKillAfter is zero in the shipped binary, which means the runner's own
// grace delay: nothing in the environment shortens it.
func execKillAfter() time.Duration { return 0 }
