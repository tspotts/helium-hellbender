package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runDemos runs scripts/demo/run.sh with a fake vhs that always fails, so a
// run that gets past the guards stops at the first tape. env is extra
// KEY=VALUE pairs.
func runDemos(t *testing.T, env ...string) (string, error) {
	t.Helper()
	fake := filepath.Join(t.TempDir(), "vhs")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(repoRoot(t), "scripts/demo/run.sh"))
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "VHS=" + fake}, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func foreignDir(t *testing.T) (dir, keep string) {
	t.Helper()
	dir = t.TempDir()
	keep = filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, keep
}

func TestDemoRunnerRefusesWithoutOptIn(t *testing.T) {
	t.Parallel()
	dir, keep := foreignDir(t)
	out, err := runDemos(t, "DEMO_DIR="+dir)
	if err == nil {
		t.Fatalf("run.sh ran without HH_DEMOS=1:\n%s", out)
	}
	contains(t, out, "HH_DEMOS=1")
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("run.sh touched DEMO_DIR without the opt-in: %v", err)
	}
}

func TestDemoRunnerNeverDeletesADirItDidNotMake(t *testing.T) {
	t.Parallel()
	dir, keep := foreignDir(t)
	out, err := runDemos(t, "HH_DEMOS=1", "DEMO_DIR="+dir)
	if err == nil {
		t.Fatalf("run.sh used a foreign non-empty DEMO_DIR:\n%s", out)
	}
	contains(t, out, "not a demo scratch dir")
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("run.sh deleted a file in a foreign DEMO_DIR: %v", err)
	}
}

func TestDemoRunnerReusesItsOwnScratchDir(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "scratch")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hh-demo-scratch"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "old.gif")
	if err := os.WriteFile(old, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The fake vhs fails the run after the scratch dir is rebuilt.
	out, _ := runDemos(t, "HH_DEMOS=1", "DEMO_DIR="+dir)
	notContains(t, out, "not a demo scratch dir")
	if _, err := os.Stat(old); err == nil {
		t.Error("old scratch contents survived the rebuild")
	}
}

func TestDemoEnvRefusesWithoutOptIn(t *testing.T) {
	t.Parallel()
	dir, keep := foreignDir(t)
	cmd := exec.Command(filepath.Join(repoRoot(t), "scripts/demo/env.sh"), dir, "/nonexistent/hh")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("env.sh ran without HH_DEMOS=1:\n%s", out)
	}
	contains(t, string(out), "HH_DEMOS=1")
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("env.sh touched DIR without the opt-in: %v", err)
	}
}

// runDemosOnly runs run.sh with a fake vhs that logs the tape it is given and
// writes the images the tape names, so a run succeeds. It returns the output,
// the tapes recorded (base names, in order) and the error. Everything lands in
// a temp dir, and one job at a time keeps the log in order.
func runDemosOnly(t *testing.T, stamps string, env ...string) (out string, recorded []string, err error) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "vhs.log")
	fake := filepath.Join(dir, "vhs")
	script := `#!/bin/sh
echo "$1" >>"$VHS_LOG"
sed -En 's/^(Output|Screenshot) "(.*)"$/\2/p' "$1" | while read -r f; do mkdir -p "$(dirname "$f")"; : >"$f"; done
`
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(repoRoot(t), "scripts/demo/run.sh"))
	cmd.Env = append([]string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "VHS=" + fake, "VHS_LOG=" + log,
		"HH_DEMOS=1", "DEMO_JOBS=1", "DEMO_DIR=" + filepath.Join(dir, "scratch"),
		"DEMO_OUT_DIR=" + filepath.Join(dir, "out"), "DEMO_STAMP_DIR=" + stamps,
	}, env...)
	b, err := cmd.CombinedOutput()
	if data, rerr := os.ReadFile(log); rerr == nil {
		for _, l := range strings.Fields(string(data)) {
			recorded = append(recorded, filepath.Base(l))
		}
	}
	return string(b), recorded, err
}

func TestDemoOnlyRecordsTheNamedTapesAndStylesAndNothingElse(t *testing.T) {
	t.Parallel()
	out, recorded, err := runDemosOnly(t, t.TempDir(), "DEMO_ONLY=teaser pill")
	if err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}
	want := map[string]bool{"teaser.tape": true, "highlight-pill.tape": true}
	if len(recorded) != len(want) {
		t.Fatalf("recorded %v, want only teaser and pill", recorded)
	}
	for _, r := range recorded {
		if !want[r] {
			t.Errorf("recorded %s, which was not named", r)
		}
	}
}

func TestDemoOnlyPrintsWhatItSkipped(t *testing.T) {
	t.Parallel()
	out, _, err := runDemosOnly(t, t.TempDir(), "DEMO_ONLY=teaser")
	if err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}
	contains(t, out, "stale_warning.tape: not selected, skipped")
	contains(t, out, "highlight pill (static): not selected, skipped")
	notContains(t, out, "teaser.tape: not selected")
}

// The stamps are untracked, so a fresh worktree has none, and any code change
// stales the rest; ONLY must record what it names whatever they say.
func TestDemoOnlyRecordsAgainEvenWhenTheStampsMatch(t *testing.T) {
	t.Parallel()
	stamps := t.TempDir()
	for i := range 2 {
		out, recorded, err := runDemosOnly(t, stamps, "DEMO_ONLY=pill")
		if err != nil {
			t.Fatalf("run %d: %v\n%s", i+1, err, out)
		}
		if len(recorded) != 1 {
			t.Errorf("run %d recorded %v, want pill once", i+1, recorded)
		}
	}
}

func TestDemoOnlyFailsOnAnUnknownNameBeforeRecording(t *testing.T) {
	t.Parallel()
	out, recorded, err := runDemosOnly(t, t.TempDir(), "DEMO_ONLY=teaser no-such-demo")
	if err == nil {
		t.Fatalf("run.sh accepted an unknown name:\n%s", out)
	}
	contains(t, out, `unknown name "no-such-demo"`)
	if len(recorded) != 0 {
		t.Errorf("recorded %v before failing on the unknown name", recorded)
	}
}

func TestJustDemosPassesOnlyToTheRunner(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("just", "--dry-run", "demos", "pill shimmer")
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("just --dry-run demos: %v\n%s", err, out)
	}
	contains(t, string(out), `DEMO_ONLY="pill shimmer"`)
}
