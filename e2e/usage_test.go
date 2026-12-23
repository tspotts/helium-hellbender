package e2e

import "testing"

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
	for _, want := range []string{"sync", "search [--long | --json]", "sources [--json]", "connect", "exec", "--option", "--dry-run", "--addr", "--config", "--version"} {
		contains(t, r.stdout, want)
	}
}
