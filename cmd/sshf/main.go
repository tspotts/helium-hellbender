package main

import (
	"os"

	"github.com/tspotts/helium-hellbender/internal/cli"
)

// version is overridden at release time via -ldflags.
var version = "0.0.0-dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, version))
}
