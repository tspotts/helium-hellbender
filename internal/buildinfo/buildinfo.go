// Package buildinfo describes the running hh binary: its name, version and
// build facts, and how --version and `hh version` render them.
package buildinfo

import "runtime/debug"

// DevVersion is the version of a build that was given none.
const DevVersion = "0.0.0-dev"

// Name is the project that builds hh; see GLOSSARY.md.
const Name = "helium-hellbender"

// Repo is where the project lives.
const Repo = "https://github.com/tspotts/helium-hellbender"

// Wordmark is the art `hh version` prints on a terminal.
const Wordmark = ""

// Info is what a build knows about itself.
type Info struct {
	Version, Commit, Date string
	Modified              bool
	GoVersion, OS, Arch   string
	Tags                  []string
}

// Collect merges the ldflags values with bi, which may be nil.
func Collect(version, commit, date string, bi *debug.BuildInfo) Info { return Info{} }

// Line is the one-line --version value.
func (i Info) Line() string { return "" }

// Block is the `hh version` report, headed by the Wordmark when art is true.
func (i Info) Block(art bool) string { return "" }
