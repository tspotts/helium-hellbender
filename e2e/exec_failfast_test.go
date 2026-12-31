package e2e

import (
	"slices"
	"strings"
	"syscall"
	"testing"
)

const (
	web3 = "web-03.example.internal"
	web4 = "web-04.example.internal"
)

// With -m 1, the first failing Host stops the run: no other Host is started.
// The Hosts never started are Skipped, listed in the summary, and not a failure
// of their own: the exit code is 6 because web-01 failed.
func TestExecFailFastStartsNoHostAfterAFailure(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 3)
	e.scriptSSH(web1, sshScript{stdout: "one\n", exit: 1})

	r := e.runSSH(bin, nil, "exec", "web", "-m", "1", "--fail-fast", "--", "uptime")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	if got := e.sshRuns(); !slices.Equal(got, []string{web1}) {
		t.Errorf("runs = %q, want only web-01", got)
	}
	want := "hh: 3 Hosts, 0 succeeded, 2 skipped\n" +
		web1 + ": exited 1\n" +
		web2 + ": skipped (--fail-fast)\n" +
		web3 + ": skipped (--fail-fast)\n"
	if !strings.HasSuffix(r.stderr, want) {
		t.Errorf("stderr does not end with\n%s\ngot:\n%s", want, r.stderr)
	}
}

// With -m 3 the three Hosts that were running when the first failed finish, and
// the fourth is never started.
func TestExecFailFastLetsRunningHostsFinish(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 4)
	e.scriptSSH(web1, sshScript{exit: 1})
	e.scriptSSH(web2, sshScript{stdout: "two\n", delay: "1"})
	e.scriptSSH(web3, sshScript{stdout: "three\n", delay: "1"})

	r := e.runSSH(bin, []string{"FAKE_SSH_BARRIER=3"}, "exec", "web", "-m", "3", "--fail-fast", "--", "uptime")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	contains(t, r.stdout, "["+web2+"] two\n")
	contains(t, r.stdout, "["+web3+"] three\n")
	if got := e.sshRuns(); !slices.Equal(got, []string{web1, web2, web3}) {
		t.Errorf("runs = %q, want the first three Hosts", got)
	}
	contains(t, r.stderr, web4+": skipped (--fail-fast)\n")
	contains(t, r.stderr, "hh: 4 Hosts, 2 succeeded, 1 skipped\n")
}

// A Skipped Host is listed in group mode's summary, and in the Joined output
// apart from the groups: never in one.
func TestExecFailFastListsSkippedHostsInEveryMode(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"-g", "-j", ""} {
		e, bin, _ := fleetEnv(t, 3)
		e.scriptSSH(web1, sshScript{exit: 1})
		args := []string{"exec", "web", "-m", "1", "--fail-fast"}
		if mode != "" {
			args = append(args, mode)
		}
		r := e.runSSH(bin, nil, append(args, "--", "uptime")...)
		if r.code != 6 {
			t.Errorf("%q: exit = %d, want 6", mode, r.code)
		}
		contains(t, r.stderr, web2+": skipped (--fail-fast)\n")
		contains(t, r.stderr, web3+": skipped (--fail-fast)\n")
		if mode == "-j" {
			contains(t, r.stdout, "skipped (--fail-fast, not started): "+web2+" "+web3+"\n")
			contains(t, r.stdout, "1 Host, 1 distinct Result")
		}
	}
}

// Without a failure the flag changes nothing.
func TestExecFailFastWithoutAFailureRunsEveryHost(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 3)
	r := e.runSSH(bin, nil, "exec", "web", "-m", "1", "--fail-fast", "--", "uptime")
	if r.code != 0 || len(e.sshRuns()) != 3 || r.stderr != "hh: 3 Hosts, 3 succeeded\n" {
		t.Errorf("got %+v, runs %q", r, e.sshRuns())
	}
}

// A Host that fails with its retries used up is what stops the run, not one
// that fails an Attempt and then works.
func TestExecFailFastWaitsForTheRetries(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 2)
	e.scriptSSHRun(web1, 1, sshScript{exit: 255})
	r := e.runSSH(bin, nil, "exec", "web", "-m", "1", "--fail-fast", "--retries", "1", "--retry-delay", "10ms", "--", "uptime")
	if r.code != 0 {
		t.Errorf("exit = %d, want 0\n%s", r.code, r.stderr)
	}
	if got := e.sshRunOrder(); !slices.Equal(got, []string{web1, web1, web2}) {
		t.Errorf("run order = %q", got)
	}
}

// --dry-run runs nothing, so there is nothing to stop.
func TestExecDryRunIgnoresFailFast(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 3)
	r := e.runSSH(bin, nil, "exec", "web", "--fail-fast", "--dry-run", "--", "uptime")
	if r.code != 0 || strings.Count(r.stdout, "\n") != 3 || strings.Contains(r.stderr, "skipped") {
		t.Errorf("got %+v", r)
	}
}

// A signal wins over --fail-fast: Ctrl-C during a run exits 130, and the Hosts it
// stopped are interrupted, not skipped.
func TestExecInterruptDuringFailFastExits130(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 3)
	e.interruptibleSSH(bin)
	e.fakeProgram(web1, "hang")

	run := e.startHH(t, bin, nil, "exec", "web", "-m", "1", "--fail-fast", "--", "uptime")
	e.waitForPids(t, web1)
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	r := run.wait()
	if r.code != 130 {
		t.Errorf("exit = %d, want 130\n%s", r.code, r.stderr)
	}
	contains(t, r.stderr, web1+": interrupted\n")
	contains(t, r.stderr, web2+": interrupted\n")
	if strings.Contains(r.stderr, "skipped") {
		t.Errorf("a Host was skipped, not interrupted:\n%s", r.stderr)
	}
}
