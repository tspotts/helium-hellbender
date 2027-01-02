package e2e

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	web1 = "web-01.example.internal"
	web2 = "web-02.example.internal"
)

// A Host whose ssh exits 255 and then works is retried and succeeds: the run
// exits 0, each retry is announced on stderr, and the summary says the Host took
// two Attempts. What the first Attempt printed stays in line mode.
func TestExecRetriesAHostWhoseSSHExited255(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 2)
	e.scriptSSH(web1, sshScript{stdout: "ok\n"})
	e.scriptSSHRun(web1, 1, sshScript{stdout: "first try\n", stderr: "ssh: connect refused\n", exit: 255})
	e.scriptSSH(web2, sshScript{stdout: "two\n"})

	r := e.runSSH(bin, nil, "exec", "web", "--retries", "2", "--retry-delay", "10ms", "--", "uptime")
	if r.code != 0 {
		t.Errorf("exit = %d, want 0\n%s", r.code, r.stderr)
	}
	if got := e.sshRuns(); !slices.Equal(got, []string{web1, web1, web2}) {
		t.Errorf("runs = %q, want web-01 twice and web-02 once", got)
	}
	contains(t, r.stdout, "["+web1+"] first try\n")
	contains(t, r.stdout, "["+web1+"] ok\n")
	contains(t, r.stderr, "["+web1+"] retrying (1/2): ssh exited 255\n")
	if !strings.HasSuffix(r.stderr, "hh: 2 Hosts, 2 succeeded\n"+web1+": succeeded after 2 attempts\n") {
		t.Errorf("the summary does not name the Attempts:\n%s", r.stderr)
	}
}

// With every Attempt at 255 the retries are used up: 1 + 2 runs, two
// announcements, a failing Result and a summary line with the Attempt count.
func TestExecStopsRetryingWhenTheRetriesAreUsedUp(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSH(web1, sshScript{stderr: "ssh: connect refused\n", exit: 255})

	r := e.runSSH(bin, nil, "exec", "web", "--retries", "2", "--retry-delay", "10ms", "--", "uptime")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	if got := e.sshRuns(); len(got) != 3 {
		t.Errorf("ssh ran %d times, want 3", len(got))
	}
	contains(t, r.stderr, "["+web1+"] retrying (1/2): ssh exited 255\n")
	contains(t, r.stderr, "["+web1+"] retrying (2/2): ssh exited 255\n")
	if !strings.HasSuffix(r.stderr, "hh: 1 Host, 0 succeeded\n"+web1+": unreachable (3 attempts)\n") {
		t.Errorf("the summary does not end as expected:\n%s", r.stderr)
	}
}

// Only 255 is retried: a Remote command that exits 1 ran, and runs once.
func TestExecDoesNotRetryARemoteExitStatus(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSH(web1, sshScript{exit: 1})

	r := e.runSSH(bin, nil, "exec", "web", "--retries", "3", "--retry-delay", "10ms", "--", "false")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	if got := e.sshRuns(); len(got) != 1 {
		t.Errorf("ssh ran %d times, want 1", len(got))
	}
	if strings.Contains(r.stderr, "retrying") || strings.Contains(r.stderr, "attempts") {
		t.Errorf("stderr mentions a retry:\n%s", r.stderr)
	}
	contains(t, r.stderr, web1+": exited 1\n")
}

// A timeout is final: the command may already have run, so it is never retried.
func TestExecDoesNotRetryATimeout(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSHFile(web1, "hang", longSleep)

	start := time.Now()
	r := e.runSSH(bin, nil, "exec", "web", "--retries", "3", "--retry-delay", "10ms", "--timeout", "1s", "--", "sleep", "99")
	if elapsed := time.Since(start); elapsed > promptly {
		t.Errorf("hh took %v", elapsed)
	}
	if got := e.sshRuns(); len(got) != 1 {
		t.Errorf("ssh ran %d times, want 1", len(got))
	}
	contains(t, r.stderr, web1+": timed out after 1s\n")
	if strings.Contains(r.stderr, "retrying") {
		t.Errorf("a timeout was retried:\n%s", r.stderr)
	}
}

// --timeout counts each Attempt on its own: an Attempt that fails fast and one
// that succeeds in time pass a timeout that their sum would break.
func TestExecTimeoutCountsEachAttemptOnItsOwn(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSHRun(web1, 1, sshScript{exit: 255, delay: "1.2"})
	e.scriptSSH(web1, sshScript{stdout: "ok\n", delay: "1.2"})

	r := e.runSSH(bin, nil, "exec", "web", "--retries", "1", "--retry-delay", "10ms", "--timeout", "2s", "--", "uptime")
	if r.code != 0 {
		t.Errorf("exit = %d, want 0\n%s", r.code, r.stderr)
	}
}

// A retrying Host keeps its slot: with -m 1 no other Host starts between its
// Attempts.
func TestExecRetryingHostKeepsItsSlot(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 2)
	e.scriptSSHRun(web1, 1, sshScript{exit: 255})

	r := e.runSSH(bin, nil, "exec", "web", "-m", "1", "--retries", "1", "--retry-delay", "200ms", "--", "uptime")
	if r.code != 0 {
		t.Errorf("exit = %d, want 0\n%s", r.code, r.stderr)
	}
	if got := e.sshRunOrder(); !slices.Equal(got, []string{web1, web1, web2}) {
		t.Errorf("run order = %q, want web-01 twice, then web-02", got)
	}
}

// --join keeps only the last Attempt's output, and the retry is still announced.
func TestExecJoinKeepsOnlyTheLastAttemptsOutput(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSHRun(web1, 1, sshScript{stdout: "stale\n", exit: 255})
	e.scriptSSH(web1, sshScript{stdout: "fresh\n"})

	r := e.runSSH(bin, nil, "exec", "web", "-j", "--retries", "1", "--retry-delay", "10ms", "--", "uptime")
	if r.code != 0 {
		t.Errorf("exit = %d, want 0\n%s", r.code, r.stderr)
	}
	contains(t, r.stdout, "fresh\n")
	if strings.Contains(r.stdout, "stale") {
		t.Errorf("the Joined output has an earlier Attempt's output:\n%s", r.stdout)
	}
	contains(t, r.stderr, "["+web1+"] retrying (1/1): ssh exited 255\n")
}

func TestExecRetryFlagsNeedValidValues(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	for _, args := range [][]string{
		{"--retries", "-1"},
		{"--retries", "many"},
		{"--retries"},
		{"--retry-delay", "soon"},
		{"--retry-delay", "-1s"},
	} {
		argv := append([]string{"exec", "web"}, args...)
		r := e.runSSH(bin, nil, append(argv, "--", "uptime")...)
		if r.code != 2 {
			t.Errorf("%v: exit = %d, want 2", args, r.code)
		}
	}
}

// --retries 0 is no retry at all (the default is 3; see TestExecRetriesByDefault).
func TestExecRetriesZeroRunsOnce(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSH(web1, sshScript{exit: 255})
	r := e.runSSH(bin, nil, "exec", "web", "--retries", "0", "--", "uptime")
	if got := e.sshRuns(); len(got) != 1 || r.code != 6 {
		t.Errorf("runs = %q, exit = %d", got, r.code)
	}
}
