// Package cli implements the sshf command line.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/tspotts/helium-hellbender/internal/config"
)

// Exit codes.
const (
	ExitOK      = 0
	ExitError   = 1
	ExitUsage   = 2
	ExitNoMatch = 3
	ExitPartial = 5
)

type app struct {
	out, err io.Writer
	cfg      *config.Config
}

// Run executes sshf with args (excluding argv[0]) and returns the exit code.
func Run(args []string, stdout, stderr io.Writer, version string) int {
	a := &app{out: stdout, err: stderr}

	var configFlag string
	var rest []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--version":
			fmt.Fprintf(stdout, "sshf %s\n", version)
			return ExitOK
		case "--config":
			if i+1 >= len(args) {
				return a.usage("--config needs a value")
			}
			configFlag = args[i+1]
			i++
		default:
			rest = append(rest, args[i])
		}
	}

	cfg, err := config.Load(config.DefaultPath(configFlag))
	if errors.Is(err, config.ErrNotFound) {
		fmt.Fprintf(stderr, "sshf: no config file found at %s\nCreate one, for example:\n\n%s", config.DefaultPath(configFlag), config.Example)
		return ExitError
	}
	if err != nil {
		fmt.Fprintf(stderr, "sshf: %v\n", err)
		return ExitError
	}
	a.cfg = cfg
	_ = rest
	return ExitOK
}

func (a *app) usage(msg string) int {
	fmt.Fprintf(a.err, "sshf: %s\n", msg)
	return ExitUsage
}
