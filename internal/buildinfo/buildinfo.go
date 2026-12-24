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

// WordmarkArt is the lettering of the Wordmark: plain ASCII, no colour, so it
// needs no NO_COLOR handling. The help pages set text beside it (Banner).
const WordmarkArt = ` _     _
| |__ | |__
| '_ \| '_ \
| | | | | | |
|_| |_|_| |_|`

// Wordmark is the art `hh version` prints on a terminal: the lettering, then
// the project's name.
const Wordmark = WordmarkArt + "\n" + Name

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

// bannerGap is the number of columns between the art and the text beside it.
const bannerGap = 2

// BannerRow is one line of the Banner in three parts, so a caller can colour the
// art and the text apart. Gap is the spaces between them, and is empty on a row
// with no text.
type BannerRow struct{ Art, Gap, Text string }

// BannerRows are the rows of the Banner: the Wordmark's art with the name and
// version, where the source is, when it was built and the licence beside it, in
// one column. The first row of the art has no text, so the title sits on the
// second.
func (i Info) BannerRows() []BannerRow {
	about := []string{"", Name + " (v" + strings.TrimPrefix(i.Version, "v") + ")", "Source: " + Repo}
	if i.Date != "" {
		about = append(about, "Built: "+i.Date)
	}
	about = append(about, "MIT License")
	rows := strings.Split(WordmarkArt, "\n")
	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	out := make([]BannerRow, len(rows))
	for n, row := range rows {
		out[n] = BannerRow{Art: row}
		if n < len(about) && about[n] != "" {
			out[n].Gap = strings.Repeat(" ", width+bannerGap-len(row))
			out[n].Text = about[n]
		}
	}
	return out
}

// Banner heads the help pages, as sshp's help is headed: the BannerRows, each
// on a line. It ends with one newline.
func (i Info) Banner() string {
	var b strings.Builder
	for _, r := range i.BannerRows() {
		b.WriteString(r.Art + r.Gap + r.Text + "\n")
	}
	return b.String()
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
