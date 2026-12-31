package e2e

import (
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// waitForRuns waits until the fake ssh has been started for each target.
func (e *env) waitForRuns(t *testing.T, targets ...string) {
	t.Helper()
	interruptWaitFor(t, "the fake ssh to be started for "+strings.Join(targets, ", "), func() bool {
		runs := e.sshRuns()
		for _, target := range targets {
			if !slices.Contains(runs, target) {
				return false
			}
		}
		return true
	})
}

// A status report on SIGUSR1 counts the Hosts and names each running Host with
// its Attempt and how long it has run, on stderr, and the run goes on to the same
// Results. In Joined output, which prints nothing until the end, it is the only
// sign of life.
func TestExecStatusReportOnSIGUSR1(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"", "-g", "-j"} {
		e, bin, _ := fleetEnv(t, 3)
		e.scriptSSH(web1, sshScript{stdout: "one\n", delay: "3"})
		e.scriptSSH(web2, sshScript{stdout: "two\n", delay: "3"})
		e.scriptSSH(web3, sshScript{stdout: "three\n"})
		args := []string{"exec", "web", "-m", "2"}
		if mode != "" {
			args = append(args, mode)
		}
		run := e.startHH(t, bin, nil, append(args, "--", "uptime")...)
		e.waitForRuns(t, web1, web2)
		if err := run.cmd.Process.Signal(syscall.SIGUSR1); err != nil {
			t.Fatal(err)
		}
		interruptWaitFor(t, "the status report", func() bool { return strings.Contains(run.stderr.String(), "status:") })
		r := run.wait()

		if r.code != 0 {
			t.Errorf("%q: exit = %d, want 0\n%s", mode, r.code, r.stderr)
		}
		contains(t, r.stderr, "hh: status: 1 pending, 2 running, 0 finished (0 failed)\n")
		for _, target := range []string{web1, web2} {
			if !regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(target) + `: attempt 1, \d+(\.\d)?m?s\n`).MatchString(r.stderr) {
				t.Errorf("%q: no line for %s with its Attempt and elapsed time:\n%s", mode, target, r.stderr)
			}
		}
		if strings.Contains(r.stderr, "  "+web3+":") {
			t.Errorf("%q: the report names a Host that was not running:\n%s", mode, r.stderr)
		}
		if strings.Contains(r.stderr, "pid") {
			t.Errorf("%q: the report has a pid:\n%s", mode, r.stderr)
		}
		for _, want := range []string{"one", "two", "three"} {
			contains(t, r.stdout, want)
		}
		contains(t, r.stderr, "hh: 3 Hosts, 3 succeeded\n")
	}
}

// The line of a retrying Host has its current Attempt number.
func TestExecStatusReportNamesTheAttempt(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSHRun(web1, 1, sshScript{exit: 255})
	e.scriptSSH(web1, sshScript{delay: "3"})
	run := e.startHH(t, bin, nil, "exec", "web", "--retries", "1", "--retry-delay", "10ms", "--", "uptime")
	interruptWaitFor(t, "the second Attempt", func() bool { return len(e.sshRuns()) == 2 })
	if err := run.cmd.Process.Signal(syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	r := run.wait()
	if !regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(web1) + `: attempt 2, `).MatchString(r.stderr) {
		t.Errorf("no attempt 2 line:\n%s", r.stderr)
	}
}

// Finished and failed Hosts are counted.
func TestExecStatusReportCountsFinishedAndFailedHosts(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 3)
	e.scriptSSH(web1, sshScript{exit: 1})
	e.scriptSSH(web2, sshScript{})
	e.scriptSSH(web3, sshScript{delay: "3"})
	run := e.startHH(t, bin, nil, "exec", "web", "-j", "--", "uptime")
	e.waitForRuns(t, web1, web2, web3)
	// web-01 and web-02 have ended once their output is flushed; wait for the
	// report to say so rather than for a moment to pass.
	interruptWaitFor(t, "two Hosts to finish", func() bool {
		_ = run.cmd.Process.Signal(syscall.SIGUSR1)
		return strings.Contains(run.stderr.String(), "1 running, 2 finished (1 failed)")
	})
	run.wait()
}
