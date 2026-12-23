package e2e

import (
	"slices"
	"testing"
)

// exec_confirm is the Setting that turns off the question `hh exec` asks before
// it runs (ADR 0020). It is a boolean like the other on/off Settings, it has a
// flag of its own, and it defaults to true.
func TestExecConfirmIsABooleanSetting(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		settings string
	}{
		{"false", "[settings]\nexec_confirm = false\n"},
		{"true", "[settings]\nexec_confirm = true\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin, argv := execEnv(t, c.settings)
			r := e.runSSH(bin, nil, "exec", "web-01", "--dry-run", "--", "id")
			if want := sshLine(defaultOptions, "web-01.example.internal", "id"); r.code != 0 || r.stdout != want {
				t.Fatalf("got %+v\nwant stdout: %s", r, want)
			}
			sshNotRun(t, argv)
		})
	}
}

func TestExecConfirmThatIsNotABooleanIsAConfigError(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\nexec_confirm = \"yes\"\n")
	r := e.runC("exec", "web", "--dry-run", "--", "id")
	if r.code != 1 || r.stdout != "" {
		t.Fatalf("got %+v", r)
	}
	// The same error the other boolean Settings give: it names the key and the
	// types, and does not call the key unknown.
	contains(t, r.stderr, `settings.exec_confirm`)
	contains(t, r.stderr, "destination has type boolean")
	notContains(t, r.stderr, "unknown config keys")
}

// The Setting has a flag, like every Setting (docs/configuration.md): a bool
// takes --exec-confirm and --no-exec-confirm, before or after the command.
func TestExecConfirmHasAFlag(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	want := sshLine(defaultOptions, "web-01.example.internal", "id")
	for _, args := range [][]string{
		{"--no-exec-confirm", "exec", "web-01", "--dry-run", "--", "id"},
		{"--exec-confirm", "exec", "web-01", "--dry-run", "--", "id"},
		{"exec", "web-01", "--no-exec-confirm", "--dry-run", "--", "id"},
	} {
		r := e.runSSH(bin, nil, args...)
		if r.code != 0 || r.stdout != want {
			t.Errorf("%q: got %+v\nwant stdout: %s", args, r, want)
		}
	}
}

// With stdin not a terminal nothing can answer the question, so an Exec that
// would ask is a usage error that says how to run it anyway, and it starts
// nothing: a script that forgot the flag is told, not run and not left waiting.
func TestExecWithoutATerminalAndWithoutYesIsAUsageError(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		settings string
		args     []string // after "exec web-01"
		stdin    string
	}{
		{"default Settings, stdin at EOF", "", nil, ""},
		// An answer waiting on stdin is not read: a pipe is not a terminal.
		{"default Settings, stdin holds a yes", "", nil, "y\n"},
		{"exec_confirm = true", "[settings]\nexec_confirm = true\n", nil, ""},
		{"--exec-confirm beats exec_confirm = false", "[settings]\nexec_confirm = false\n", []string{"--exec-confirm"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin, argv := execEnv(t, c.settings)
			args := append(append([]string{"exec", "web-01"}, c.args...), "--", "uname", "-r")
			r := e.runSSHStdin(bin, c.stdin, nil, args...)
			if r.code != 2 || r.stdout != "" {
				t.Fatalf("got %+v", r)
			}
			contains(t, r.stderr, "stdin and stderr are not terminals")
			contains(t, r.stderr, "--yes")
			contains(t, r.stderr, "exec_confirm = false")
			if runs := e.sshRuns(); len(runs) != 0 {
				t.Errorf("ssh ran for %v", runs)
			}
			sshNotRun(t, argv)
		})
	}
}

// --yes, exec_confirm = false and --no-exec-confirm each run the Remote command
// with no question and no terminal, and hh never reads its stdin to look for an
// answer: a "n" waiting there changes nothing.
func TestExecRunsWithoutAskingWhenToldNotTo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		settings string
		args     []string // after "exec web-01"
	}{
		{"--yes", "", []string{"--yes"}},
		{"exec_confirm = false", "[settings]\nexec_confirm = false\n", nil},
		{"--no-exec-confirm", "", []string{"--no-exec-confirm"}},
		{"--yes beats --exec-confirm", "", []string{"--exec-confirm", "--yes"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin, _ := execEnv(t, c.settings)
			e.scriptSSH("web-01.example.internal", sshScript{stdout: "ok\n"})
			args := append(append([]string{"exec", "web-01"}, c.args...), "--", "uname", "-r")
			r := e.runSSHStdin(bin, "n\n", nil, args...)
			if r.code != 0 || r.stdout != "[web-01.example.internal] ok\n" || r.stderr != "hh: 1 Host, 1 succeeded\n" {
				t.Fatalf("got %+v", r)
			}
			if got, want := e.sshRuns(), []string{"web-01.example.internal"}; !slices.Equal(got, want) {
				t.Errorf("ssh ran for %q, want %q", got, want)
			}
		})
	}
}

// --dry-run prints one ssh line per Host and never asks and never runs, whether
// or not exec_confirm is on, and with no terminal it is no usage error.
func TestExecDryRunNeverAsksAndNeverRuns(t *testing.T) {
	t.Parallel()
	for _, settings := range []string{"", "[settings]\nexec_confirm = true\n", "[settings]\nexec_confirm = false\n"} {
		e, bin, argv := execEnv(t, settings)
		r := e.runSSH(bin, nil, "exec", "web-0", "--dry-run", "--", "uname", "-r")
		want := sshLine(defaultOptions, "web-01.example.internal", "uname -r") +
			sshLine(defaultOptions, "web-02.example.internal", "uname -r") +
			sshLine(defaultOptions, "web-03.example.internal", "uname -r")
		if r.code != 0 || r.stdout != want || r.stderr != "" {
			t.Errorf("settings %q: got %+v\nwant stdout:\n%s", settings, r, want)
		}
		sshNotRun(t, argv)
	}
}
