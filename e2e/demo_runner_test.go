package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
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
