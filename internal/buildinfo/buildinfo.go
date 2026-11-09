// Package buildinfo describes the running hh binary: its name, version and
// build facts, and how --version and `hh version` render them.
package buildinfo

import (
	"runtime"
	"runtime/debug"
	"strings"
)

// DevVersion is the version of a build that was given none.
const DevVersion = "0.0.0-dev"

// Name is the project that builds hh; see GLOSSARY.md.
const Name = "helium-hellbender"

// Repo is where the project lives.
const Repo = "https://github.com/tspotts/helium-hellbender"

// Wordmark is the art `hh version` prints on a terminal: plain ASCII, no
// colour, so it needs no NO_COLOR handling.
const Wordmark = ` _     _
| |__ | |__
| '_ \| '_ \
| | | | | | |
|_| |_|_| |_|
helium-hellbender`

// Info is what a build knows about itself.
type Info struct {
	Version, Commit, Date string
	Modified              bool
	GoVersion, OS, Arch   string
	Tags                  []string
}

// Collect merges the ldflags values with bi, which may be nil. ldflags values
// win; for a plain `go install` build (version still DevVersion) the module
// version and VCS stamps in bi fill the gaps.
func Collect(version, commit, date string, bi *debug.BuildInfo) Info {
	i := Info{
		Version: version, Commit: commit, Date: date,
		GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
	}
	if bi == nil {
		return i
	}
	fromVCS := version == DevVersion
	if v := bi.Main.Version; fromVCS && v != "" && v != "(devel)" {
		i.Version = v
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if fromVCS && i.Commit == "" {
				i.Commit = s.Value
			}
		case "vcs.time":
			if fromVCS && i.Date == "" {
				i.Date = s.Value
			}
		case "vcs.modified":
			i.Modified = s.Value == "true"
		case "-tags":
			if s.Value != "" {
				i.Tags = strings.Split(s.Value, ",")
			}
		}
	}
	return i
}

// Line is the one-line --version value.
func (i Info) Line() string {
	line := "hh (" + Name + ") " + i.Version
	switch {
	case i.Commit != "" && i.Date != "":
		return line + " (" + i.Commit + ", " + i.Date + ")"
	case i.Commit != "":
		return line + " (" + i.Commit + ")"
	case i.Date != "":
		return line + " (" + i.Date + ")"
	}
	return line
}

// Block is the `hh version` report, headed by the Wordmark when art is true.
func (i Info) Block(art bool) string {
	var b strings.Builder
	if art {
		b.WriteString(Wordmark + "\n\n")
	}
	b.WriteString("hh (" + Name + ") " + i.Version + "\n")
	if i.Commit != "" {
		commit := i.Commit
		if i.Modified {
			commit += " (dirty)"
		}
		b.WriteString("commit:   " + commit + "\n")
	}
	if i.Date != "" {
		b.WriteString("date:     " + i.Date + "\n")
	}
	b.WriteString("go:       " + i.GoVersion + "\n")
	b.WriteString("platform: " + i.OS + "/" + i.Arch + "\n")
	if len(i.Tags) > 0 {
		b.WriteString("tags:     " + strings.Join(i.Tags, ",") + "\n")
	}
	b.WriteString("repo:     " + Repo + "\n")
	return b.String()
}
