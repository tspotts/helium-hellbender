package e2e

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// These tests start hh, wait until fake ssh children are running, and send hh a
// signal. They start real processes, so everything that waits has a generous
// bound (interruptWait) and every process the fake recorded is killed when the
// test ends, pass or fail, so a red run leaves nothing behind.

// interruptedSummary is the end of stderr when four Hosts were run, db-01
// finished and the other three (two running, one never started) were
// interrupted.
const interruptedSummary = "hh: 4 Hosts, 1 succeeded\n" +
	"web-01.example.internal: interrupted\n" +
	"web-02.example.internal: interrupted\n" +
	"web-03.example.internal: interrupted\n"

// interruptWait bounds each wait. A run that has not done what it should by
// then has failed; it is not a slow machine.
const interruptWait = 30 * time.Second

// interruptibleSSH puts a second fake ssh in front of the one in connect_test.go
// (it becomes ssh-base). For a target with a program in fake/prog, the new fake
// records the pid of its shell (fake/pids/<target>.sh) and runs the program;
// the program can call hang (sleep for two minutes in a child, whose pid goes to
// fake/pids/<target>.sleep) or snooze N. Every other target, and every `ssh -G`
// probe, goes to the first fake unchanged.
//
// UNVERIFIED: hand-written, not a recording of ssh. It knows only the argv
// shapes hh builds (`-o k=v ... -- target words` for an Exec).
func (e *env) interruptibleSSH(binDir string) {
	e.t.Helper()
	e.putFakeSSHBehind(binDir)
	d := e.fakeDir()
	script := `#!/bin/sh
# UNVERIFIED: hand-written fake, not a recording of ssh.
d='` + d + `'
base="$(dirname "$0")/ssh-base"
if [ "$1" = "-G" ]; then exec "$base" "$@"; fi
` + fakeSSHTarget + `
t=$(tgt "$@")
[ -f "$d/prog/$t" ] || exec "$base" "$@"
mkdir -p "$d/pids"
echo $$ > "$d/pids/$t.sh"
snooze() {
  sleep "$1" &
  echo $! > "$d/pids/$t.sleep"
  wait $!
}
hang() { snooze 120; }
. "$d/prog/$t"
`
	if err := os.WriteFile(filepath.Join(binDir, "ssh"), []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(d, "prog"), 0o755); err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(e.killRecordedPids)
}

// fakeProgram is what the interruptible fake does when run for target: shell
// text that may call hang and snooze.
func (e *env) fakeProgram(target, program string) {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.fakeDir(), "prog", target), []byte(program+"\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// recordedPids is the pid in each file the fake wrote to fake/pids, by file
// name (<target>.sh or <target>.sleep). A file that is empty or half written is
// left out.
func (e *env) recordedPids() map[string]int {
	files, _ := filepath.Glob(filepath.Join(e.fakeDir(), "pids", "*"))
	pids := map[string]int{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
			pids[filepath.Base(f)] = pid
		}
	}
	return pids
}

// killRecordedPids kills every process the fake recorded, and the process group
// of each shell, so a test that failed leaves no child running.
func (e *env) killRecordedPids() {
	for name, pid := range e.recordedPids() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		if strings.HasSuffix(name, ".sh") {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	}
}

// pidGone reports whether the process is gone. A zombie is gone: it has died
// and only its parent's wait (or init's, for an orphan) is still due.
func pidGone(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return errors.Is(err, syscall.ESRCH)
	}
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err != nil || strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

// interruptWaitFor polls cond until it holds, and fails the test if it does not
// within interruptWait.
func interruptWaitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(interruptWait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("gave up waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// waitForPids waits until the fake has recorded a shell and a sleep for each
// target, which is when its fake ssh is running.
func (e *env) waitForPids(t *testing.T, targets ...string) {
	t.Helper()
	interruptWaitFor(t, "the fake ssh runs to start: "+strings.Join(targets, ", "), func() bool {
		pids := e.recordedPids()
		for _, target := range targets {
			if pids[target+".sh"] == 0 || pids[target+".sleep"] == 0 {
				return false
			}
		}
		return true
	})
}

// assertEveryRecordedPidGone fails unless every process the fake recorded is
// gone. A shell's sleep is a grandchild of hh, so this is what shows that the
// whole process group was signalled and not just the script.
func (e *env) assertEveryRecordedPidGone(t *testing.T) {
	t.Helper()
	pids := e.recordedPids()
	if len(pids) == 0 {
		t.Fatal("the fake recorded no pids, so the test proved nothing")
	}
	interruptWaitFor(t, "every fake child to be gone", func() bool {
		for _, pid := range pids {
			if !pidGone(pid) {
				return false
			}
		}
		return true
	})
}

// interruptBuffer is a bytes.Buffer that the test can read while hh is still
// writing to it.
type interruptBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (w *interruptBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *interruptBuffer) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// interruptRun is hh, started and still running.
type interruptRun struct {
	t              *testing.T
	cmd            *exec.Cmd
	stdout, stderr *interruptBuffer
	exited         chan struct{} // closed once code and the buffers are final
	code           int           // the exit status; -1 when a signal ended hh
}

// startHH starts hh with the fake ssh first on PATH and does not wait for it.
// The test kills it when it ends if it is still running.
func (e *env) startHH(t *testing.T, binDir string, extraEnv []string, args ...string) *interruptRun {
	t.Helper()
	r := e.newInterruptRun(t, binDir, extraEnv, args...)
	r.cmd.Stdout = r.stdout
	r.start()
	return r
}

// startHHToPipe is startHH with hh's stdout a pipe that the test reads, as in
// `hh exec ... | head -1`; run.stdout stays empty.
func (e *env) startHHToPipe(t *testing.T, binDir string, extraEnv []string, args ...string) (*interruptRun, io.ReadCloser) {
	t.Helper()
	r := e.newInterruptRun(t, binDir, extraEnv, args...)
	pipe, err := r.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	r.start()
	return r, pipe
}

func (e *env) newInterruptRun(t *testing.T, binDir string, extraEnv []string, args ...string) *interruptRun {
	cmd := exec.Command(binPath, append([]string{"--config", e.config}, args...)...)
	cmd.Env = append([]string{
		"HOME=" + e.root,
		"HH_SSH_CONFIG_FILES=" + e.sshConfig,
		"PATH=" + binDir + ":" + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(e.root, "xdg-config"),
		"XDG_CACHE_HOME=" + filepath.Join(e.root, "xdg-cache"),
		"XDG_STATE_HOME=" + filepath.Join(e.root, "xdg-state"),
	}, extraEnv...)
	r := &interruptRun{t: t, cmd: cmd, stdout: &interruptBuffer{}, stderr: &interruptBuffer{}, exited: make(chan struct{})}
	cmd.Stderr = r.stderr
	return r
}

func (r *interruptRun) start() {
	if err := r.cmd.Start(); err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = r.cmd.Process.Kill() })
	go func() {
		err := r.cmd.Wait()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			r.code = ee.ExitCode()
		}
		close(r.exited)
	}()
}

// waitForStdout waits until what hh has printed on stdout contains want.
func (r *interruptRun) waitForStdout(want string) {
	r.t.Helper()
	interruptWaitFor(r.t, "hh to print "+strconv.Quote(want), func() bool {
		return strings.Contains(r.stdout.String(), want)
	})
}

// wait waits for hh to exit and returns what it printed.
func (r *interruptRun) wait() result {
	r.t.Helper()
	select {
	case <-r.exited:
	case <-time.After(interruptWait):
		r.t.Fatalf("hh had not exited %v later\nstdout:\n%s\nstderr:\n%s", interruptWait, r.stdout, r.stderr)
	}
	return result{r.stdout.String(), r.stderr.String(), r.code}
}

// With -m 2 over four Hosts: db-01 finishes and prints, web-01 and web-02 are
// running (their fake ssh sleeps), and web-03 has not started because both slots
// are taken. A signal stops hh with nothing left running: the children's whole
// process groups are signalled, so the sleeps the fake scripts started die too.
func TestExecInterruptStopsTheRunAndLeavesNothingRunning(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		sig  syscall.Signal
	}{
		{"SIGINT", syscall.SIGINT},
		{"SIGTERM", syscall.SIGTERM},
		{"SIGHUP", syscall.SIGHUP},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin, _ := execEnv(t, "")
			e.interruptibleSSH(bin)
			e.scriptSSH("db-01.example.internal", sshScript{stdout: "finished before the signal\n"})
			e.fakeProgram("web-01.example.internal", "hang")
			e.fakeProgram("web-02.example.internal", "hang")

			run := e.startHH(t, bin, nil, "exec", "example", "-m", "2", "--", "uname", "-r")
			run.waitForStdout("[db-01.example.internal] finished before the signal\n")
			// web-02 starts only when db-01 has ended and freed its slot, so once
			// both hang, db-01's Result is settled and the signal cannot reach it.
			e.waitForPids(t, "web-01.example.internal", "web-02.example.internal")
			if err := run.cmd.Process.Signal(c.sig); err != nil {
				t.Fatal(err)
			}
			r := run.wait()

			if r.code != 130 {
				t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
			}
			e.assertEveryRecordedPidGone(t)
			if got := e.recordedPids(); len(got) != 4 {
				t.Errorf("recorded pids %v, want a shell and a sleep for each of the two Hosts that hang", got)
			}
			// The Host that finished is in the output and is not named as a failure.
			contains(t, r.stdout, "[db-01.example.internal] finished before the signal\n")
			notContains(t, r.stderr, "db-01.example.internal:")
			// Those still running, and the one that never started, are named.
			if !strings.HasSuffix(r.stderr, interruptedSummary) {
				t.Errorf("stderr does not end with the summary:\n%s", r.stderr)
			}
			// web-03 was never started: the fake ssh ran for db-01 alone (the two
			// that hang are not in this log).
			if got, want := e.sshRuns(), []string{"db-01.example.internal"}; !slices.Equal(got, want) {
				t.Errorf("the fake ssh ran for %q besides the two that hang, want %q", got, want)
			}
		})
	}
}

// A run nobody interrupts is what it was: the Results, the summary and exit 0,
// and every child is gone when hh has exited.
func TestExecWithoutASignalLeavesNoChildBehind(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.interruptibleSSH(bin)
	e.fakeProgram("web-01.example.internal", "snooze 0.2; echo one")
	e.fakeProgram("web-02.example.internal", "snooze 0.2; echo two")

	run := e.startHH(t, bin, nil, "exec", "web", "--", "uname", "-r")
	r := run.wait()
	if r.code != 0 || r.stderr != "hh: 3 Hosts, 3 succeeded\n" {
		t.Errorf("got %+v", r)
	}
	contains(t, r.stdout, "[web-01.example.internal] one\n")
	contains(t, r.stdout, "[web-02.example.internal] two\n")
	e.assertEveryRecordedPidGone(t)
}

// A child that ignores SIGTERM (its script and its sleep both do) is killed once
// the grace delay is over, and hh still exits 130. HH_EXEC_KILL_AFTER, which only
// a binary built with -tags hhtest reads, shortens the delay for the test.
func TestExecInterruptKillsAChildThatIgnoresSIGTERMAfterTheGraceDelay(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.interruptibleSSH(bin)
	e.scriptSSH("db-01.example.internal", sshScript{stdout: "finished before the signal\n"})
	e.fakeProgram("web-01.example.internal", "trap '' TERM; hang")
	e.fakeProgram("web-02.example.internal", "hang")
	e.fakeProgram("web-03.example.internal", "hang")

	// With -m 3, web-03 starts only when db-01 has finished and freed its slot.
	run := e.startHH(t, bin, []string{"HH_EXEC_KILL_AFTER=1s"}, "exec", "example", "-m", "3", "--", "uname", "-r")
	run.waitForStdout("[db-01.example.internal] finished before the signal\n")
	e.waitForPids(t, "web-01.example.internal", "web-02.example.internal", "web-03.example.internal")
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	r := run.wait()

	if r.code != 130 {
		t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
	}
	e.assertEveryRecordedPidGone(t)
	if !strings.HasSuffix(r.stderr, interruptedSummary) {
		t.Errorf("stderr does not end with the summary:\n%s", r.stderr)
	}
}

// A second signal while hh waits for the children skips the grace delay and
// kills them. The delay here is ten minutes, so hh exits inside the test's bound
// only because of the second signal. The first one is known to have been handled
// once web-02, which does not ignore SIGTERM, is gone.
func TestExecInterruptSecondSignalSkipsTheGraceDelay(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.interruptibleSSH(bin)
	e.scriptSSH("db-01.example.internal", sshScript{stdout: "finished before the signal\n"})
	e.fakeProgram("web-01.example.internal", "trap '' TERM; hang")
	e.fakeProgram("web-02.example.internal", "hang")
	e.fakeProgram("web-03.example.internal", "hang")

	// With -m 3, web-03 starts only when db-01 has finished and freed its slot.
	run := e.startHH(t, bin, []string{"HH_EXEC_KILL_AFTER=10m"}, "exec", "example", "-m", "3", "--", "uname", "-r")
	run.waitForStdout("[db-01.example.internal] finished before the signal\n")
	e.waitForPids(t, "web-01.example.internal", "web-02.example.internal", "web-03.example.internal")
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	web02 := e.recordedPids()["web-02.example.internal.sleep"]
	interruptWaitFor(t, "the first signal to end web-02", func() bool { return pidGone(web02) })
	select {
	case <-run.exited:
		t.Fatal("hh exited on the first signal although web-01 ignores SIGTERM and the delay is ten minutes")
	default:
	}
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	r := run.wait()

	if r.code != 130 {
		t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
	}
	e.assertEveryRecordedPidGone(t)
	if !strings.HasSuffix(r.stderr, interruptedSummary) {
		t.Errorf("stderr does not end with the summary:\n%s", r.stderr)
	}
}

// hh exec ... | head -1: once the reader has gone away, hh's next write to
// stdout fails. Go ends a program on a broken pipe to stdout unless SIGPIPE is
// handled, which would leave the children running in their groups, so hh must
// stop the run itself: kill the children, say nothing to the dead pipe, exit 1.
//
// Twelve Hosts under -m 4: four run and wait until the test has closed the
// pipe, then print more and hang; eight never start.
func TestExecStopsWhenTheReaderOfStdoutGoesAway(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 12)
	e.interruptibleSSH(bin)
	for _, target := range targets {
		e.fakeProgram(target, `echo "before the pipe closes"
while [ ! -f "$d/release" ]; do snooze 0.1; done
i=0; while [ "$i" -lt 20 ]; do echo "after the pipe closes $i"; i=$((i + 1)); done
hang`)
	}

	run, stdout := e.startHHToPipe(t, bin, nil, "exec", "web", "-m", "4", "--", "uname", "-r")
	first := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		first <- line
	}()
	select {
	case line := <-first:
		body, ok := strings.CutPrefix(line, "[")
		label, rest, found := strings.Cut(body, "] ")
		if !ok || !found || rest != "before the pipe closes\n" {
			t.Fatalf("the first line hh printed is %q", line)
		}
		// That Host's fake ssh is running, so there is a child to be left behind.
		e.waitForPids(t, label)
	case <-time.After(interruptWait):
		t.Fatal("hh printed nothing")
	}
	// head has its line and exits: the pipe has no reader from here on.
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.fakeDir(), "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := run.wait()

	if r.code != 1 {
		t.Errorf("exit = %d, want 1\nstderr:\n%s", r.code, r.stderr)
	}
	e.assertEveryRecordedPidGone(t)
	for _, bad := range []string{"panic", "goroutine", "SIGPIPE", "broken pipe"} {
		notContains(t, r.stderr, bad)
	}
	// The Results are not printed: stdout is dead, and a list of interrupted
	// Hosts on the terminal would say nothing the user asked to see.
	notContains(t, r.stderr, "interrupted")
}

// Ctrl-C in a pipeline (hh exec ... | grep, then Ctrl-C) sends SIGINT to hh and to
// the reader alike, so the reader is gone when hh's children write their last
// words while they are stopped. Ctrl-C comes first, so that is what the exit
// code says: 130, with the summary, not the 1 of a reader that went away on its
// own (see TestExecStopsWhenTheReaderOfStdoutGoesAway).
//
// The order is fixed by the test and not by timing: the reader has gone before
// the signal is sent, and the Host writes only when it is stopped (its shell
// prints on SIGTERM).
func TestExecInterruptIsStill130WhenStdoutHasClosedByThen(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.interruptibleSSH(bin)
	e.fakeProgram("web-01.example.internal", `trap 'echo "stopped by SIGTERM"; exit 0' TERM
echo "before the pipe closes"
hang`)

	run, stdout := e.startHHToPipe(t, bin, nil, "exec", "web-01", "--", "uname", "-r")
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || line != "[web-01.example.internal] before the pipe closes\n" {
		t.Fatalf("the first line hh printed is %q (%v)", line, err)
	}
	e.waitForPids(t, "web-01.example.internal")
	// The reader has gone, as when Ctrl-C ends grep; then the signal.
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	r := run.wait()

	if r.code != 130 {
		t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
	}
	e.assertEveryRecordedPidGone(t)
	if want := "hh: 1 Host, 0 succeeded\nweb-01.example.internal: interrupted\n"; !strings.HasSuffix(r.stderr, want) {
		t.Errorf("stderr does not end with the summary:\n%s", r.stderr)
	}
}

// A signal can come while hh is still resolving Hosts: `ssh -G` runs any Match
// exec of the user's config and can take a while. hh must already be handling
// signals then: it stops the probes, runs nothing, says every Host was
// interrupted and exits 130, and no probe is left running.
//
// UNVERIFIED: the fake ssh is hand-written. Its -G hangs, as a Match exec
// command that does not return would make the real one.
func TestExecInterruptDuringTheProbeStopsTheRun(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "[settings]\nprobe_ssh_config = true\n")
	e.putFakeSSHBehind(bin)
	d := e.fakeDir()
	script := `#!/bin/sh
# UNVERIFIED: hand-written fake, not a recording of ssh.
d='` + d + `'
if [ "$1" = "-G" ]; then
  mkdir -p "$d/pids"
  echo $$ > "$d/pids/probe-$$.sh"
  exec sleep 120
fi
exec "$(dirname "$0")/ssh-base" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.killRecordedPids)

	run := e.startHH(t, bin, nil, "exec", "example", "--", "uname", "-r")
	interruptWaitFor(t, "a probe to start", func() bool { return len(e.recordedPids()) > 0 })
	if err := run.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	r := run.wait()

	if r.code != 130 {
		t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
	}
	e.assertEveryRecordedPidGone(t)
	if !strings.Contains(r.stderr, "hh: 4 Hosts, 0 succeeded\n") || !strings.Contains(r.stderr, ": interrupted\n") {
		t.Errorf("stderr has no summary of interrupted Hosts:\n%s", r.stderr)
	}
}

// Every Host has succeeded and the Joined report is blocked on a stdout whose
// reader has stopped reading. The second signal gives up on the write, so the
// report is cut short: that is an interrupted run (130), not a clean 0, though
// no Host was interrupted.
func TestExecSecondSignalOnABlockedJoinedReportIsStill130(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 20)
	e.interruptibleSSH(bin)
	for _, target := range targets {
		// 80 lines of 100 bytes each that no other Host prints: more than the
		// 8 KiB the report shows of each, and 20 Hosts of it fill any pipe.
		e.fakeProgram(target, `i=0; while [ $i -lt 80 ]; do echo "$t line $i xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"; i=$((i + 1)); done`)
	}
	run, stdout := e.startHHToPipe(t, bin, nil, "exec", "web", "-j", "--", "uname", "-r")
	defer stdout.Close() // open and never read
	interruptWaitFor(t, "every Host to have run", func() bool {
		pids := e.recordedPids()
		for _, target := range targets {
			if pids[target+".sh"] == 0 {
				return false
			}
		}
		return true
	})
	// The Hosts are done when every fake shell has gone; then the report is
	// written, and a moment later it is blocked on the pipe nobody reads.
	interruptWaitFor(t, "every Host to have ended", func() bool {
		for _, target := range targets {
			if !pidGone(e.recordedPids()[target+".sh"]) {
				return false
			}
		}
		return true
	})
	time.Sleep(300 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	r := run.wait()

	if r.code != 130 {
		t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
	}
}

// The summary is the last thing hh writes, and a stderr that cannot take it is a
// failure like any other write to stderr: exit 1, not the 0 the Hosts earned.
func TestExecExits1WhenTheSummaryCannotBeWritten(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{})
	run := e.newInterruptRun(t, bin, nil, "exec", "web-01", "--", "true")
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	pr.Close() // the reader has gone: every write to pw fails
	run.cmd.Stderr = pw
	run.cmd.Stdout = run.stdout
	run.start()
	pw.Close()
	r := run.wait()

	if r.code != 1 {
		t.Errorf("exit = %d, want 1 (stdout %q)", r.code, r.stdout)
	}
}

// A dry run resolves Hosts the same way, so a signal during its probes ends it
// the same way: exit 130, and no probe left running.
func TestExecDryRunInterruptDuringTheProbeExits130(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "[settings]\nprobe_ssh_config = true\n")
	e.putFakeSSHBehind(bin)
	script := `#!/bin/sh
# UNVERIFIED: hand-written fake, not a recording of ssh.
d='` + e.fakeDir() + `'
if [ "$1" = "-G" ]; then
  mkdir -p "$d/pids"
  echo $$ > "$d/pids/probe-$$.sh"
  exec sleep 120
fi
exec "$(dirname "$0")/ssh-base" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.killRecordedPids)
	run := e.startHH(t, bin, nil, "exec", "example", "--dry-run", "--", "uname", "-r")
	interruptWaitFor(t, "a probe to start", func() bool { return len(e.recordedPids()) > 0 })
	if err := run.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	r := run.wait()
	if r.code != 130 {
		t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
	}
	e.assertEveryRecordedPidGone(t)
}

// Whatever hh writes to a closed stderr, even before the run starts (a Query
// warning, a dry run), is an exit 1 and not a death by SIGPIPE.
func TestExecExits1OnAClosedStderrBeforeTheRun(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"exec", "!!web-01", "--dry-run", "--", "true"}, // a warning
		{"exec", "nomatchatall", "--", "true"},          // no match
	} {
		e, bin, _ := execEnv(t, "")
		run := e.newInterruptRun(t, bin, nil, args...)
		pr, pw, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		pr.Close()
		run.cmd.Stderr = pw
		run.cmd.Stdout = run.stdout
		run.start()
		pw.Close()
		if r := run.wait(); r.code != 1 {
			t.Errorf("%q: exit = %d, want 1", args, r.code)
		}
	}
}

// Every ssh has exited, but a process it started goes on printing into the
// pipes, so hh is still draining them when the signal comes. The signal must
// stop that: the group is signalled and hh exits 130.
func TestExecInterruptWhileOutputIsStillDrainingExits130(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.interruptibleSSH(bin)
	e.fakeProgram("web-01.example.internal", `(while :; do echo still here; sleep 0.1; done) &
echo "the ssh itself is done"`)
	run := e.startHH(t, bin, nil, "exec", "web-01", "--", "uname", "-r")
	run.waitForStdout("the ssh itself is done\n")
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	r := run.wait()
	if r.code != 130 {
		t.Errorf("exit = %d, want 130\nstderr:\n%s", r.code, r.stderr)
	}
}
