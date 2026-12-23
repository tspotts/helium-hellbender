//go:build hhtest

package cli

import (
	"os"
	"time"
)

// execKillAfter lets the end-to-end tests shorten the grace delay between the
// SIGTERM and the SIGKILL that stop an Exec: HH_EXEC_KILL_AFTER is a Go
// duration such as 1s. It exists only in binaries built with -tags hhtest.
func execKillAfter() time.Duration {
	d, _ := time.ParseDuration(os.Getenv("HH_EXEC_KILL_AFTER"))
	return d
}
