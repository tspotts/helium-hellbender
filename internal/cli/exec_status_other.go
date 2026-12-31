//go:build !darwin

package cli

import (
	"os"
	"syscall"
)

// statusSignals ask a running Exec for its status report. Only macOS has SIGINFO.
var statusSignals = []os.Signal{syscall.SIGUSR1}
