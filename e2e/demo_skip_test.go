package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnchangedRecordingsAreSkippedOnTheNextRun(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	args := append(writeTapes(t, tapeNames...), "highlights")
	env := []string{"DEMO_STYLES=amber shimmer"}
	if out, code, _, _ := runRunShIn(t, work, args, "3", env...); code != 0 {
		t.Fatalf("first run exit %d:\n%s", code, out)
	}
	out, code, log, _ := runRunShIn(t, work, args, "3", env...)
	if code != 0 {
		t.Fatalf("second run exit %d:\n%s", code, out)
	}
	if got := started(log); len(got) != 0 {
		t.Errorf("second run recorded %v, want nothing (no input changed)", got)
	}
	contains(t, out, "unchanged")
}

func TestOnlyTheChangedTapeIsRecordedAgain(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	args := writeTapes(t, tapeNames...)
	if out, code, _, _ := runRunShIn(t, work, args, "3"); code != 0 {
		t.Fatalf("first run exit %d:\n%s", code, out)
	}
	changed := args[0] // teaser.tape
	f, err := os.OpenFile(changed, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("Sleep 1s\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	out, code, log, _ := runRunShIn(t, work, args, "3")
	if code != 0 {
		t.Fatalf("second run exit %d:\n%s", code, out)
	}
	if got := started(log); len(got) != 1 || got[0] != "teaser.tape" {
		t.Errorf("recorded %v, want only teaser.tape:\n%s", got, out)
	}
}

func TestDemoForceRecordsEverythingAgain(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	args := writeTapes(t, tapeNames...)
	if out, code, _, _ := runRunShIn(t, work, args, "3"); code != 0 {
		t.Fatalf("first run exit %d:\n%s", code, out)
	}
	out, code, log, _ := runRunShIn(t, work, args, "3", "DEMO_FORCE=1")
	if code != 0 {
		t.Fatalf("forced run exit %d:\n%s", code, out)
	}
	if got := len(started(log)); got != len(tapeNames) {
		t.Errorf("forced run recorded %d tapes, want %d:\n%s", got, len(tapeNames), out)
	}
}

func TestAMissingImageIsRecordedAgain(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	args := writeTapes(t, tapeNames...)
	if out, code, _, dir := runRunShIn(t, work, args, "3"); code != 0 {
		t.Fatalf("first run exit %d:\n%s", code, out)
	} else if err := os.Remove(filepath.Join(dir, "teaser.gif")); err != nil {
		t.Fatal(err)
	}
	out, code, log, _ := runRunShIn(t, work, args, "3")
	if code != 0 {
		t.Fatalf("second run exit %d:\n%s", code, out)
	}
	if got := started(log); len(got) != 1 || got[0] != "teaser.tape" {
		t.Errorf("recorded %v, want only teaser.tape:\n%s", got, out)
	}
}

func TestAFailedRecordingLeavesNoStamp(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	args := writeTapes(t, "teaser")
	if _, code, _, _ := runRunShIn(t, work, args, "1", "FAKE_VHS_FAIL_TAPE=teaser.tape"); code == 0 {
		t.Fatal("run.sh succeeded although vhs failed")
	}
	out, code, log, _ := runRunShIn(t, work, args, "1")
	if code != 0 {
		t.Fatalf("rerun exit %d:\n%s", code, out)
	}
	if got := started(log); len(got) != 1 {
		t.Errorf("rerun recorded %v, want teaser.tape again after the failure:\n%s", got, out)
	}
	if b, _ := os.ReadFile(filepath.Join(work, "out", "teaser.gif")); !strings.Contains(string(b), "x") {
		t.Error("no image after the rerun")
	}
}
