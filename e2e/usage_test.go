package e2e

import (
	"strings"
	"testing"
)

func TestUnknownFlagsExitUsage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	e.runC("sync")
	for _, args := range [][]string{
		{"--bogus"},
		{"alpha", "--bogus"},
		{"connect", "--bogus"},
		{"search", "--bogus"},
		{"sync", "--bogus"},
		{"sources", "--bogus"},
	} {
		r := e.runC(args...)
		if r.code != 2 {
			t.Errorf("%v: exit %d, want 2 (%+v)", args, r.code, r)
		}
		contains(t, r.stderr, "--bogus")
	}
}

func TestArgsAfterDoubleDashArePassthroughNotFlags(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	r := e.runC("alpha", "--dry-run", "--", "-A", "ls", "--bogus")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "-A ls --bogus")
}

func TestHelpListsAllCommands(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("--help")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"sync", "search [--long | --json]", "sources [--json]", "connect", "exec", "--dry-run", "--addr", "--config", "--version"} {
		contains(t, r.stdout, want)
	}
	// exec has no confirmation to skip (ADR 0020).
	notContains(t, r.stdout, "--yes")
}

// The usage text lists the exit codes, including 6, which exec uses when a
// Host's Result was not success.
func TestHelpListsTheExitCodes(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("--help")
	_, codes, ok := strings.Cut(r.stdout, "EXIT CODES:\n")
	if !ok {
		t.Fatalf("no exit codes in the usage text:\n%s", r.stdout)
	}
	if rest, _, found := strings.Cut(codes, "\n\n"); found {
		codes = rest
	}
	got := map[string]string{}
	for _, l := range lines(codes) {
		if strings.HasPrefix(l, "   ") {
			continue // the rest of a description that wraps
		}
		f := strings.Fields(l)
		got[f[0]] = strings.Join(f[1:], " ")
	}
	for _, code := range []string{"0", "1", "2", "3", "4", "5", "6", "130"} {
		if got[code] == "" {
			t.Errorf("exit code %s is not listed:\n%s", code, codes)
		}
	}
	contains(t, got["6"], "exec")
}
