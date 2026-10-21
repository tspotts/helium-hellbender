package main

import (
	"runtime/debug"
	"testing"
)

func TestVersionStringUsesLdflagsWithCommitAndDate(t *testing.T) {
	got := versionString("1.2.3", "abc1234", "2026-01-02T03:04:05Z", nil)
	if want := "1.2.3 (abc1234, 2026-01-02T03:04:05Z)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestVersionStringWithoutCommitOrDateIsBare(t *testing.T) {
	if got := versionString("1.2.3", "", "", nil); got != "1.2.3" {
		t.Errorf("got %q", got)
	}
}

func TestVersionStringFallsBackToBuildInfoForGoInstall(t *testing.T) {
	bi := &debug.BuildInfo{
		Main: debug.Module{Version: "v0.4.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "deadbeef"},
			{Key: "vcs.time", Value: "2026-03-04T00:00:00Z"},
		},
	}
	got := versionString(devVersion, "", "", bi)
	if want := "v0.4.0 (deadbeef, 2026-03-04T00:00:00Z)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestVersionStringKeepsDevWhenBuildInfoHasNoVersion(t *testing.T) {
	bi := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}
	if got := versionString(devVersion, "", "", bi); got != devVersion {
		t.Errorf("got %q", got)
	}
}
