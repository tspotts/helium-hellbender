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
