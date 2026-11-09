package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
)

// staleSetup syncs an inventory file, deletes it and syncs again so the
// Scope is Stale, and returns a runner for Run against that environment.
func staleSetup(t *testing.T, settings string) func(args ...string) (stdout, stderr string, code int) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	inv := filepath.Join(root, "a.ini")
	cfg := filepath.Join(root, "config.toml")
	if err := os.WriteFile(inv, []byte("web1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := "[settings]\n" + settings + "\n[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + inv + "\"]\n" + invT()
	if err := os.WriteFile(cfg, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, string, int) {
		var so, se bytes.Buffer
		code := Run(append([]string{"--config", cfg}, args...), &so, &se, buildinfo.Collect("test", "", "", nil))
		return so.String(), se.String(), code
	}
	run("sync")
	os.Remove(inv)
	run("sync")
	return run
}

func withTTY(t *testing.T, tty bool) {
	old := isTerminal
	isTerminal = func(io.Writer) bool { return tty }
	t.Cleanup(func() { isTerminal = old })
}

func TestStaleWarningOnTTYOnly(t *testing.T) {
	run := staleSetup(t, "")

	withTTY(t, true)
	_, se, _ := run("search", "web1")
	if strings.Count(se, "\n") != 1 {
		t.Errorf("want exactly one warning line, got %q", se)
	}
	if !strings.HasPrefix(se, "hh: warning: inv/") || !strings.Contains(se, "sync failed") {
		t.Errorf("warning should name the failing Scope and the cause, got %q", se)
	}

	withTTY(t, false)
	_, se, _ = run("search", "web1")
	if se != "" {
		t.Errorf("no TTY must be silent, got %q", se)
	}
}

func TestStaleWarningNeverWithJSON(t *testing.T) {
	run := staleSetup(t, "")
	withTTY(t, true)
	_, se, _ := run("search", "--json", "web1")
	if se != "" {
		t.Errorf("--json must not warn, got %q", se)
	}
}

func TestWarnStaleFalseSilencesWarning(t *testing.T) {
	run := staleSetup(t, "warn_stale = false")
	withTTY(t, true)
	_, se, _ := run("search", "web1")
	if se != "" {
		t.Errorf("warn_stale=false must be silent, got %q", se)
	}
}

func TestNoWarningWhenNothingIsStale(t *testing.T) {
	run := staleSetup(t, "")
	os.WriteFile(filepath.Join(os.Getenv("HOME"), "a.ini"), []byte("web1\n"), 0o644)
	run("sync")
	withTTY(t, true)
	_, se, _ := run("search", "web1")
	if se != "" {
		t.Errorf("got %q", se)
	}
}
