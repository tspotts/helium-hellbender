package e2e

import (
	"testing"
)

// -a (--anonymous) prints each line without its "[label] " prefix, so a single
// Host's output can be used as plain text. It changes nothing but the prefix:
// stdout and stderr stay on their streams, and the summary still names a Host
// that did not succeed.

// Lines come out as the Hosts printed them. Remote stdout is on stdout, remote
// stderr on stderr, and hh's own summary on stderr after it.
func TestExecAnonymousPrintsLinesWithNoLabel(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"-a", "--anonymous"} {
		t.Run(flag, func(t *testing.T) {
			t.Parallel()
			e, bin := trimEnv(t, trimInv)
			e.scriptSSH(zoneA, sshScript{stdout: "kernel a\n"})
			e.scriptSSH(zoneB, sshScript{stdout: "kernel b\n", stderr: "warning b\n"})
			r := e.runSSH(bin, nil, "exec", "web", flag, "--yes", "-m", "1", "--", "uname", "-r")
			if r.code != 0 || r.stdout != "kernel a\nkernel b\n" {
				t.Errorf("got %+v\nwant stdout: kernel a, kernel b, no label", r)
			}
			if want := "warning b\nhh: 2 Hosts, 2 succeeded\n"; r.stderr != want {
				t.Errorf("stderr = %q, want %q", r.stderr, want)
			}
		})
	}
}

// Hiding the label in the lines does not hide it in the summary, which has to
// say which Host failed; with -t that is the trimmed label.
func TestExecAnonymousStillNamesAFailedHostInTheSummary(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		flags []string
		want  string // the summary's line for web-02
	}{
		{"whole name", []string{"-a"}, zoneB + ": exited 3\n"},
		{"trimmed", []string{"-a", "-t"}, "web-02: exited 3\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin := trimEnv(t, trimInv)
			e.scriptSSH(zoneA, sshScript{stdout: "fine\n"})
			e.scriptSSH(zoneB, sshScript{stdout: "bad\n", exit: 3})
			r := e.runSSH(bin, nil, append(append([]string{"exec", "web"}, c.flags...), "--yes", "-m", "1", "--", "deploy")...)
			if r.code != 6 || r.stdout != "fine\nbad\n" {
				t.Errorf("got %+v\nwant exit 6 and stdout: fine, bad", r)
			}
			if want := "hh: 2 Hosts, 1 succeeded\n" + c.want; r.stderr != want {
				t.Errorf("stderr = %q, want %q", r.stderr, want)
			}
		})
	}
}
