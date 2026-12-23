package e2e

import (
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
