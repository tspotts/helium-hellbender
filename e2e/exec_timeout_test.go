package e2e

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// longSleep is how many seconds a fake ssh that must outlive hh's --timeout
// sleeps, and promptly is what a run that did not wait for it must beat. Both
// are far from any timeout these tests give, so a loaded machine cannot turn
// one into the other; a failing run costs longSleep seconds.
const (
	longSleep = "45"
	promptly  = 30 * time.Second
)

// scriptSSHFile adds one file to a target's script directory for the fake ssh
// (see fakeSSH): "hang" or "holdpipe", whose content is a number of seconds.
func (e *env) scriptSSHFile(target, name, content string) {
	e.t.Helper()
	dir := filepath.Join(e.fakeDir(), "script", target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// sshPid is the pid the fake ssh wrote under name in fake/pids: a target, for
// the run that hung, or target+".bg" for the sleep it left behind.
func (e *env) sshPid(name string) int {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.fakeDir(), "pids", name))
	if err != nil {
		e.t.Fatalf("the fake ssh recorded no pid for %s: %v", name, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		e.t.Fatalf("pid file %s: %v", name, err)
	}
	return pid
}

// killLeftSleeps ends, when the test is over, every background sleep a fake ssh
// left holding hh's output pipes, so none outlives the test. A run that hh
// killed and reaped is not touched: its pid could be another process's by now.
func (e *env) killLeftSleeps() {
	e.t.Helper()
	e.t.Cleanup(func() {
		pids, _ := filepath.Glob(filepath.Join(e.fakeDir(), "pids", "*.bg"))
		for _, p := range pids {
			if b, err := os.ReadFile(p); err == nil {
				if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}
		}
	})
}

// requireGone fails the test if the process pid is still there.
func requireGone(t *testing.T, what string, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("%s (pid %d) is still running after hh exited (kill -0 says %v)", what, pid, err)
	}
}

// --timeout bounds each Host's run. The Host that outlives it is killed and its
// Result is timed out, with what it had printed; the others finish as usual.
func TestExecTimeoutEndsAHostThatRunsTooLong(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "partial\n", stderr: "warning\n"})
	e.scriptSSHFile("web-01.example.internal", "hang", longSleep)
	e.scriptSSH("web-02.example.internal", sshScript{stdout: "two\nmore\n"})
	e.scriptSSH("web-03.example.internal", sshScript{stdout: "three\n", stderr: "careful\n"})

	start := time.Now()
	r := e.runSSH(bin, nil, "exec", "web", "--timeout", "2s", "--", "uname", "-r")
	if elapsed := time.Since(start); elapsed > promptly {
		t.Errorf("hh took %v, so it waited for the fake's %ss sleep", elapsed, longSleep)
	}
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}

	got := hostLines(r.stdout)
	slices.Sort(got)
	want := []string{
		"[web-01.example.internal] partial", // what the slow Host had printed
		"[web-02.example.internal] more",
		"[web-02.example.internal] two",
		"[web-03.example.internal] three",
	}
	if !slices.Equal(got, want) {
		t.Errorf("stdout lines:\n%q\nwant:\n%q", got, want)
	}
	gotErr := hostLines(r.stderr)
	slices.Sort(gotErr)
	wantErr := []string{"[web-01.example.internal] warning", "[web-03.example.internal] careful"}
	if !slices.Equal(gotErr, wantErr) {
		t.Errorf("stderr lines:\n%q\nwant:\n%q", gotErr, wantErr)
	}
	wantSummary := "hh: 3 Hosts, 2 succeeded\n" +
		"web-01.example.internal: timed out after 2s\n"
	if !strings.HasSuffix(r.stderr, wantSummary) {
		t.Errorf("stderr does not end with the summary:\n%s", r.stderr)
	}

	// The killed child is gone: hh did not leave it running.
	requireGone(t, "the timed-out ssh", e.sshPid("web-01.example.internal"))
}

// A timed-out Host's slot is free again: with -m 1 the next Host starts, and it
// starts only after the timeout killed the first, not beside it.
func TestExecTimeoutFreesTheHostsSlot(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSHFile("web-01.example.internal", "hang", longSleep)
	e.scriptSSH("web-02.example.internal", sshScript{stdout: "two\n"})

	start := time.Now()
	r := e.runSSH(bin, nil, "exec", "web", "!web-03", "-m", "1", "--timeout", "2s", "--", "true")
	if elapsed := time.Since(start); elapsed > promptly {
		t.Errorf("hh took %v, so the slow Host kept its slot", elapsed)
	}
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	contains(t, r.stdout, "[web-02.example.internal] two\n")
	contains(t, r.stderr, "web-01.example.internal: timed out after 2s\n")

	// A lower bound, which holds by construction: the second run began at least
	// most of the timeout after the first (the first was killed at 2s).
	started := func(target string) time.Time {
		fi, err := os.Stat(filepath.Join(e.fakeDir(), "argv", target))
		if err != nil {
			t.Fatalf("%s never ran: %v", target, err)
		}
		return fi.ModTime()
	}
	if gap := started("web-02.example.internal").Sub(started("web-01.example.internal")); gap < time.Second {
		t.Errorf("web-02 started %v after web-01, so it did not wait for web-01's slot", gap)
	}
}

// Without --timeout nothing is killed, however long a Host takes.
func TestExecWithoutTimeoutNeverKillsASlowHost(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "late\n", delay: "3"})
	r := e.runSSH(bin, nil, "exec", "web-01", "--", "true")
	if r.code != 0 || r.stdout != "[web-01.example.internal] late\n" || r.stderr != "hh: 1 Host, 1 succeeded\n" {
		t.Errorf("got %+v", r)
	}
}

// A --timeout that is not a duration above zero starts nothing.
func TestExecTimeoutThatIsNotAPositiveDurationIsAUsageError(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	const notADuration = `exec: --timeout needs a duration such as 30s or 2m, got "`
	const notPositive = `exec: --timeout needs a duration above zero, got "`
	for _, c := range []struct {
		name string
		args []string
		want string // in stderr
	}{
		{"zero", []string{"--timeout", "0"}, notPositive + `0"`},
		{"zero seconds", []string{"--timeout", "0s"}, notPositive + `0s"`},
		{"negative", []string{"--timeout", "-5s"}, notPositive + `-5s"`},
		{"not a duration", []string{"--timeout", "soon"}, notADuration + `soon"`},
		{"a number with no unit", []string{"--timeout", "30"}, notADuration + `30"`},
		{"no value", []string{"--timeout"}, "exec: --timeout needs a value"},
		{"with --dry-run", []string{"--dry-run", "--timeout", "soon"}, notADuration + `soon"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			args := append([]string{"exec", "web"}, c.args...)
			r := e.runSSH(bin, nil, append(args, "--", "uname")...)
			if r.code != 2 || r.stdout != "" {
				t.Errorf("got %+v", r)
			}
			contains(t, r.stderr, c.want)
			if runs := e.sshRuns(); len(runs) != 0 {
				t.Errorf("ssh ran for %v", runs)
			}
			sshNotRun(t, argv)
		})
	}
}

// A child that has exited can still have a local process holding its output
// pipes (a ProxyCommand, a ControlPersist master). hh does not wait for that
// process: after a short delay it closes the pipes and goes on. The Host's
// Result comes from the exit status, with the output printed so far. The fake
// leaves a sleep behind that holds the pipes for longSleep seconds.
func TestExecProcessHoldingTheOutputOpenDoesNotHoldUpTheRun(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.killLeftSleeps()
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "done\n"})
	e.scriptSSHFile("web-01.example.internal", "holdpipe", longSleep)

	start := time.Now()
	r := e.runSSH(bin, nil, "exec", "web-01", "--", "true")
	if elapsed := time.Since(start); elapsed > promptly {
		t.Errorf("hh took %v, so it waited for the sleep holding its output", elapsed)
	}
	if r.code != 0 || r.stdout != "[web-01.example.internal] done\n" || r.stderr != "hh: 1 Host, 1 succeeded\n" {
		t.Errorf("got %+v", r)
	}
}

// The delay does not change what a failing Host's Result is: it still comes
// from the exit status.
func TestExecProcessHoldingTheOutputOpenDoesNotChangeAFailingResult(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.killLeftSleeps()
	e.scriptSSH("web-02.example.internal", sshScript{stdout: "partial\n", stderr: "boom\n", exit: 3})
	e.scriptSSHFile("web-02.example.internal", "holdpipe", longSleep)

	start := time.Now()
	r := e.runSSH(bin, nil, "exec", "web-02", "--", "true")
	if elapsed := time.Since(start); elapsed > promptly {
		t.Errorf("hh took %v, so it waited for the sleep holding its output", elapsed)
	}
	if r.code != 6 || r.stdout != "[web-02.example.internal] partial\n" {
		t.Errorf("got %+v", r)
	}
	wantErr := "[web-02.example.internal] boom\nhh: 1 Host, 0 succeeded\nweb-02.example.internal: exited 3\n"
	if r.stderr != wantErr {
		t.Errorf("stderr = %q, want %q", r.stderr, wantErr)
	}
}

// Killing a timed-out ssh does not end a process it started, so the pipes can
// still be held when the Host is timed out: the run ends anyway.
func TestExecTimedOutHostWhoseOutputIsStillHeldDoesNotHoldUpTheRun(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.killLeftSleeps()
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "partial\n"})
	e.scriptSSHFile("web-01.example.internal", "hang", longSleep)
	e.scriptSSHFile("web-01.example.internal", "holdpipe", longSleep)

	start := time.Now()
	r := e.runSSH(bin, nil, "exec", "web-01", "--timeout", "2s", "--", "true")
	if elapsed := time.Since(start); elapsed > promptly {
		t.Errorf("hh took %v, so it waited for the sleep holding its output", elapsed)
	}
	if r.code != 6 || r.stdout != "[web-01.example.internal] partial\n" {
		t.Errorf("got %+v", r)
	}
	wantErr := "hh: 1 Host, 0 succeeded\nweb-01.example.internal: timed out after 2s\n"
	if r.stderr != wantErr {
		t.Errorf("stderr = %q, want %q", r.stderr, wantErr)
	}
	requireGone(t, "the timed-out ssh", e.sshPid("web-01.example.internal"))
}

// The exec page names --timeout, and the overview says that a timed-out Host
// is one of the ways exec exits 6. (TestCompletionScriptsCoverUsageText then
// holds both completion scripts to offering it.)
func TestHelpListsExecTimeout(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	contains(t, e.run("exec", "--help").stdout, "--timeout <dur>")
	// The sentence wraps in the table, so read it with its line breaks closed up.
	codes := strings.Join(helpSection(t, e.run("--help").stdout, "EXIT CODES"), " ")
	contains(t, strings.Join(strings.Fields(codes), " "), "exec: a Host did not succeed (the Remote command failed, it was unreachable, or it timed out)")
}

// --timeout takes a value, so nothing is offered after it, in either shell.
func TestCompletionOffersNothingAfterExecTimeout(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"bash", "zsh"} {
		complete := completer(t, shell)
		for _, words := range [][]string{
			{"hh", "exec", "web", "--timeout", "-"},
			{"hh", "exec", "web", "--timeout", ""},
		} {
			if got := complete(words...); got != "" {
				t.Errorf("%s %v = %q, want nothing", shell, words, got)
			}
		}
	}
}
