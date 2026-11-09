// Command hh finds Hosts across Sources and connects to them.
package main

import (
	"os"
	"runtime/debug"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
	"github.com/tspotts/helium-hellbender/internal/cli"
)

// Overridden at release time via -ldflags "-X main.version=... -X main.commit=...
// -X main.date=..." (see .goreleaser.yaml).
var (
	version = buildinfo.DevVersion
	commit  = ""
	date    = ""
)

func main() {
	bi, _ := debug.ReadBuildInfo()
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, buildinfo.Collect(version, commit, date, bi)))
}
