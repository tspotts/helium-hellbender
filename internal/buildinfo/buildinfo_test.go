package buildinfo

import (
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLineNamesTheCommandAndTheProject(t *testing.T) {
	got := Collect("1.2.3", "abc1234", "2026-01-02T03:04:05Z", nil).Line()
	if want := "hh (helium-hellbender) 1.2.3 (abc1234, 2026-01-02T03:04:05Z)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLineWithoutCommitOrDateIsBare(t *testing.T) {
	got := Collect("1.2.3", "", "", nil).Line()
	if want := "hh (helium-hellbender) 1.2.3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLineWithOnlyCommitOrOnlyDate(t *testing.T) {
	if got, want := Collect("1.2.3", "abc1234", "", nil).Line(), "hh (helium-hellbender) 1.2.3 (abc1234)"; got != want {
		t.Errorf("commit only: got %q, want %q", got, want)
	}
	if got, want := Collect("1.2.3", "", "2026-01-02", nil).Line(), "hh (helium-hellbender) 1.2.3 (2026-01-02)"; got != want {
		t.Errorf("date only: got %q, want %q", got, want)
	}
}

func TestCollectFallsBackToBuildInfoForGoInstall(t *testing.T) {
	bi := &debug.BuildInfo{
		Main: debug.Module{Version: "v0.4.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "deadbeef"},
			{Key: "vcs.time", Value: "2026-03-04T00:00:00Z"},
		},
	}
	got := Collect(DevVersion, "", "", bi).Line()
	if want := "hh (helium-hellbender) v0.4.0 (deadbeef, 2026-03-04T00:00:00Z)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCollectKeepsDevWhenBuildInfoHasNoVersion(t *testing.T) {
	bi := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}
	got := Collect(DevVersion, "", "", bi).Line()
	if want := "hh (helium-hellbender) " + DevVersion; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCollectReadsTheToolchainAndPlatform(t *testing.T) {
	i := Collect("1.2.3", "", "", nil)
	if i.GoVersion != runtime.Version() || i.OS != runtime.GOOS || i.Arch != runtime.GOARCH {
		t.Errorf("got %q %q %q", i.GoVersion, i.OS, i.Arch)
	}
}

func TestBlockListsTheBuildFacts(t *testing.T) {
	i := Collect("1.2.3", "abc1234", "2026-01-02T03:04:05Z", nil)
	got := i.Block(false)
	for _, want := range []string{
		"hh (helium-hellbender) 1.2.3\n",
		"commit:   abc1234\n",
		"date:     2026-01-02T03:04:05Z\n",
		"go:       " + runtime.Version() + "\n",
		"platform: " + runtime.GOOS + "/" + runtime.GOARCH + "\n",
		"repo:     " + Repo + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("block missing %q:\n%s", want, got)
		}
	}
}

func TestBlockLeavesOutUnknownCommitAndDate(t *testing.T) {
	got := Collect("1.2.3", "", "", nil).Block(false)
	for _, bad := range []string{"commit:", "date:"} {
		if strings.Contains(got, bad) {
			t.Errorf("block has %q with nothing to show:\n%s", bad, got)
		}
	}
}

func TestBlockMarksADirtyTree(t *testing.T) {
	bi := &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "deadbeef"},
		{Key: "vcs.modified", Value: "true"},
	}}
	got := Collect(DevVersion, "", "", bi).Block(false)
	if want := "commit:   deadbeef (dirty)\n"; !strings.Contains(got, want) {
		t.Errorf("block missing %q:\n%s", want, got)
	}
}

func TestBlockShowsBuildTagsOnlyWhenPresent(t *testing.T) {
	tagged := &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "-tags", Value: "hhtest,hhprofile"}}}
	if got, want := Collect("1.2.3", "", "", tagged).Block(false), "tags:     hhtest,hhprofile\n"; !strings.Contains(got, want) {
		t.Errorf("block missing %q:\n%s", want, got)
	}
	plain := &debug.BuildInfo{}
	if got := Collect("1.2.3", "", "", plain).Block(false); strings.Contains(got, "tags:") {
		t.Errorf("an untagged build shows a tags line:\n%s", got)
	}
}

func TestBlockWithArtStartsWithTheWordmark(t *testing.T) {
	i := Collect("1.2.3", "", "", nil)
	if got := i.Block(true); !strings.HasPrefix(got, Wordmark+"\n") || !strings.HasSuffix(got, i.Block(false)) {
		t.Errorf("got:\n%s", got)
	}
	if strings.Contains(i.Block(false), Wordmark) {
		t.Error("the plain block carries the Wordmark")
	}
}

// The Wordmark must survive any terminal and any pipe.
func TestWordmarkIsSmallPlainAscii(t *testing.T) {
	lines := strings.Split(Wordmark, "\n")
	if Wordmark == "" || len(lines) > 10 {
		t.Fatalf("%d lines, want 1 to 10", len(lines))
	}
	for _, l := range lines {
		if utf8.RuneCountInString(l) > 40 {
			t.Errorf("%q is wider than 40 columns", l)
		}
		if l != strings.TrimRight(l, " \t") {
			t.Errorf("%q has trailing whitespace", l)
		}
		for _, r := range l {
			if r > 0x7e || r < ' ' {
				t.Errorf("%q has the non-printable-ASCII rune %q", l, r)
			}
		}
	}
	if !strings.Contains(Wordmark, Name) {
		t.Errorf("the Wordmark never says %s", Name)
	}
}

func TestBannerSetsTheAboutLinesBesideTheWordmarkArt(t *testing.T) {
	i := Collect("1.2.3", "abc123", "2026-12-18T15:56:55Z", nil)
	got := strings.Split(strings.TrimSuffix(i.Banner(), "\n"), "\n")
	art := strings.Split(WordmarkArt, "\n")
	if len(got) != len(art) {
		t.Fatalf("%d lines, want the %d rows of the art:\n%s", len(got), len(art), i.Banner())
	}
	for n, row := range art {
		if !strings.HasPrefix(got[n], row) {
			t.Errorf("line %d = %q, want it to start with the art row %q", n, got[n], row)
		}
	}
	text := strings.Join(got, "\n")
	for _, want := range []string{Name + " (v1.2.3)", "Source: " + Repo, "Built: 2026-12-18T15:56:55Z", "MIT License"} {
		if !strings.Contains(text, want) {
			t.Errorf("banner missing %q:\n%s", want, text)
		}
	}
}

// The text sits in one column, so the art and the words read as two blocks.
func TestBannerAlignsTheTextInOneColumn(t *testing.T) {
	i := Collect("1.2.3", "", "2026-12-18T15:56:55Z", nil)
	col := -1
	for _, l := range strings.Split(i.Banner(), "\n") {
		for _, key := range []string{Name + " (", "Source:", "Built:", "MIT License"} {
			if at := strings.Index(l, key); at >= 0 {
				if col >= 0 && at != col {
					t.Errorf("%q starts at column %d, the others at %d", key, at, col)
				}
				col = at
			}
		}
	}
	if col < 0 {
		t.Fatal("no text in the banner")
	}
}

func TestBannerLeavesOutBuiltWithoutADate(t *testing.T) {
	if got := Collect("1.2.3", "abc123", "", nil).Banner(); strings.Contains(got, "Built:") {
		t.Errorf("a build with no date shows a Built line:\n%s", got)
	}
}

// goreleaser's version has no "v" and a go install one has; the banner shows one.
func TestBannerShowsTheVersionWithOneV(t *testing.T) {
	for _, version := range []string{"1.2.3", "v1.2.3"} {
		got := Collect(version, "", "", nil).Banner()
		if !strings.Contains(got, "(v1.2.3)") || strings.Contains(got, "vv1.2.3") {
			t.Errorf("version %q: banner is\n%s", version, got)
		}
	}
}

// Wordmark is the art, then the name; the banner uses the art alone.
func TestWordmarkIsTheArtAndTheName(t *testing.T) {
	if Wordmark != WordmarkArt+"\n"+Name {
		t.Errorf("Wordmark = %q, want the art, a newline and %q", Wordmark, Name)
	}
}
