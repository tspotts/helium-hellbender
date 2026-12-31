//go:build darwin

package cli

import (
	"os"
	"syscall"
)

// statusSignals ask a running Exec for its status report. SIGINFO is what Ctrl-T
// sends in a terminal on macOS.
var statusSignals = []os.Signal{syscall.SIGUSR1, syscall.SIGINFO}
