package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A job that has succeeded, and whose output waits for a consumer that is slow,
// loses none of it when the timeout runs out meanwhile: the timeout bounds what
// a process outside the group may still write, not the time hh takes to hand
// over what is already in the pipe.
func TestTimeoutDoesNotCostASucceededJobItsBufferedOutputOnASlowConsumer(t *testing.T) {
	delay := shortenWaitDelay(t)
	ready := filepath.Join(t.TempDir(), "ready")
	script := `echo first; n=0; while [ ! -f "$1" ] && [ "$n" -lt 500 ]; do sleep 0.02; n=$((n + 1)); done
i=0; while [ "$i" -lt 150 ]; do echo "line $i padding padding padding padding"; i=$((i + 1)); done`
	job := Job{Label: "j", Argv: []string{"sh", "-c", script, "sh", ready}}

	var got []string
	results := Run([]Job{job}, Options{Timeout: 3 * delay, OnLine: func(l Line) {
		if l.Text == "first" {
			if err := os.WriteFile(ready, nil, 0o600); err != nil {
				t.Error(err)
			}
			time.Sleep(10 * delay) // far past the timeout and the delay after it
		}
		got = append(got, l.Text)
	}})

	want := []string{"first"}
	for i := range 150 {
		want = append(want, fmt.Sprintf("line %d padding padding padding padding", i))
	}
	if !slices.Equal(got, want) {
		t.Errorf("OnLine got %d lines, want %d", len(got), len(want))
	}
	if r := results[0]; r.Kind != Succeeded {
		t.Errorf("Result = %+v, want it to succeed", r)
	}
}

// After the first signal's grace period a process that left the group (setsid)
// cannot be reached by SIGKILL, and it keeps the pipes busy: Run must still end,
// as it does after the timeout and the second signal.
func TestStopEndsRunWhenAProcessOutsideTheGroupKeepsPrintingAfterTheGracePeriod(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl not installed")
	}
	shortenWaitDelay(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	// Bounded (15s), so that a failure leaves nothing that prints for long.
	loop := `echo $$ > "$1"; n=0; while [ "$n" -lt 300 ]; do echo x; sleep 0.05; n=$((n + 1)); done`
	outer := `perl -MPOSIX -e 'POSIX::setsid(); exec "sh","-c",$ARGV[0],"sh",$ARGV[1]' "$1" "$2" & exit 0`
	t.Cleanup(func() { killPidFile(pidFile) })
	stop := make(chan struct{})
	go func() { time.Sleep(300 * time.Millisecond); close(stop) }()
	done := make(chan []Result, 1)
	go func() {
		done <- Run([]Job{{Label: "a", Argv: []string{"sh", "-c", outer, "sh", loop, pidFile}}},
			Options{OnLine: func(Line) {}, DiscardOutput: true, Stop: stop, KillAfter: 200 * time.Millisecond})
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run was still waiting 10s after a stop and its grace period")
	}
}

// A signal that comes after ssh has exited, while a member of its group that
// ignores SIGTERM still holds the pipes, is not forgotten when the drains end
// first: Run does not return before the group is gone.
func TestStopAfterTheLeaderExitedStillKillsAMemberWhenTheDrainsEndFirst(t *testing.T) {
	old := waitDelay
	waitDelay = 400 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Cleanup(func() { killPidFile(pidFile) })
	// The leader writes the pid, lives a moment, and exits; sleep ignores SIGTERM
	// and holds the pipes without a word.
	script := `(trap '' TERM; exec sleep 30) & echo $! > "$1"; sleep 0.05; exit 0`
	stop := make(chan struct{})
	go func() {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if b, _ := os.ReadFile(pidFile); strings.HasSuffix(string(b), "\n") {
				break
			}
		}
		time.Sleep(150 * time.Millisecond) // the leader has exited, the drains have not ended
		close(stop)
	}()
	Run([]Job{{Label: "j", Argv: []string{"sh", "-c", script, "sh", pidFile}}},
		Options{OnLine: func(Line) {}, DiscardOutput: true, Stop: stop, KillAfter: 800 * time.Millisecond})

	b, _ := os.ReadFile(pidFile)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		t.Fatalf("pid file %q: %v", b, err)
	}
	if syscall.Kill(pid, 0) != syscall.ESRCH {
		// SIGKILL may have been sent a moment ago; init reaping takes a moment.
		time.Sleep(200 * time.Millisecond)
		if syscall.Kill(pid, 0) != syscall.ESRCH {
			t.Errorf("pid %d, a member of the stopped job's group, is still running when Run has returned", pid)
		}
	}
}

// killPidFile ends the process whose pid is in the file, if there is one.
func killPidFile(path string) {
	b, _ := os.ReadFile(path)
	if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}
