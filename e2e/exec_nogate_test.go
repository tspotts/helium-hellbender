package e2e

import (
	"slices"
	"testing"
)

// hh exec has no confirmation gate (ADR 0020): it runs on every matching Host
// the moment it is started, with or without a terminal, and says nothing of its
// own before the first Host's output.
func TestExecRunsWithoutATerminalAndWithoutAFlag(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		stdin string
	}{
		{"stdin at EOF", ""},
		// hh never reads its stdin for an answer: a "n" waiting there changes nothing.
		{"stdin holds an n", "n\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin, _ := execEnv(t, "")
			r := e.runSSHStdin(bin, c.stdin, nil, "exec", "web", "--", "uname", "-r")
			if r.code != 0 || r.stderr != "hh: 3 Hosts, 3 succeeded\n" {
				t.Errorf("got %+v", r)
			}
			want := []string{"web-01.example.internal", "web-02.example.internal", "web-03.example.internal"}
			if got := e.sshRuns(); !slices.Equal(got, want) {
				t.Errorf("ssh ran for %q, want %q", got, want)
			}
		})
	}
}

// --yes only ever skipped the gate, so with the gate gone it is a flag exec does
// not have, as any other that is not one of its own.
func TestExecYesIsAnUnknownFlag(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "web", "--yes", "--", "uname", "-r")
	if r.code != 2 || r.stdout != "" {
		t.Errorf("got %+v", r)
	}
	contains(t, r.stderr, `exec: unknown flag "--yes"`)
	if runs := e.sshRuns(); len(runs) != 0 {
		t.Errorf("ssh ran for %v", runs)
	}
	sshNotRun(t, argv)
}

// The exec_confirm Setting is gone with the gate, key and flags both: an unknown
// config key is an error and an unknown flag is a usage error (ADR 0011), with
// nothing left to turn the question back on.
func TestExecConfirmSettingIsGone(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\nexec_confirm = false\n")
	r := e.runC("search", "web")
	if r.code != 1 || r.stdout != "" {
		t.Errorf("exec_confirm in the config: got %+v", r)
	}
	contains(t, r.stderr, "unknown config keys: settings.exec_confirm")

	e = newEnv(t)
	e.writeConfig("[settings]\n")
	for _, flag := range []string{"--exec-confirm", "--no-exec-confirm"} {
		r := e.runC(flag, "search", "web")
		if r.code != 2 || r.stdout != "" {
			t.Errorf("%s: got %+v", flag, r)
		}
		contains(t, r.stderr, "unknown flag \""+flag+"\"")
	}
}
