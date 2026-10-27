// Command hh finds Hosts across Sources and connects to them.
package main

import (
	"os"
	"runtime/debug"

	"github.com/tspotts/helium-hellbender/internal/cli"
)

const devVersion = "0.0.0-dev"

// Overridden at release time via -ldflags "-X main.version=... -X main.commit=...
// -X main.date=..." (see .goreleaser.yaml).
var (
	version = devVersion
	commit  = ""
	date    = ""
)

// versionString renders the --version value. ldflags values win; for a plain
// `go install` build (version still the dev default) it falls back to the
// module version and VCS stamps in bi, which may be nil.
func versionString(version, commit, date string, bi *debug.BuildInfo) string {
	if version == devVersion && bi != nil {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			version = v
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if commit == "" {
					commit = s.Value
				}
			case "vcs.time":
				if date == "" {
					date = s.Value
				}
			}
		}
	}
	switch {
	case commit != "" && date != "":
		return version + " (" + commit + ", " + date + ")"
	case commit != "":
		return version + " (" + commit + ")"
	case date != "":
		return version + " (" + date + ")"
	}
	return version
}

func main() {
	bi, _ := debug.ReadBuildInfo()
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, versionString(version, commit, date, bi)))
}
