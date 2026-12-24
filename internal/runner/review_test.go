package runner

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A process that exits on its own before the timeout has the Result its exit
// gives it, even when a slow OnLine handler keeps Run waiting for the output
// until the deadline has passed. The timeout is a fact about the process, not
// about how long Run took to hand its output over.
func TestExitBeforeTheTimeoutIsNotTimedOutWhenTheHandlerIsSlow(t *testing.T) {
	job := Job{Label: "j", Argv: []string{"sh", "-c", "echo hi; exit 3"}}
	res := Run([]Job{job}, Options{
		Timeout: 300 * time.Millisecond,
		OnLine:  func(Line) { time.Sleep(600 * time.Millisecond) },
	})[0]
	if res.Kind != Exited || res.Status != 3 {
		t.Errorf("Result = kind %d status %d reason %q, want Exited with status 3", res.Kind, res.Status, res.Reason)
	}
}

// A stopped job's group is not done when its leader is: a member that ignores
// SIGTERM would outlive Ctrl-C. The group is watched until it is empty, and is
// sent SIGKILL when KillAfter has passed.
func TestStopKillsAGroupMemberThatIgnoresSIGTERMAfterTheLeaderExits(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	// The leader dies of SIGTERM while it waits; the child ignores it.
	script := "(trap '' TERM; exec sleep 30) & echo $! > " + pidFile + "; wait"
	stop := make(chan struct{})
	go func() {
		for {
			if b, _ := os.ReadFile(pidFile); strings.HasSuffix(string(b), "\n") {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		close(stop)
	}()
	Run([]Job{{Label: "j", Argv: []string{"sh", "-c", script}}}, Options{Stop: stop, KillAfter: 300 * time.Millisecond})

	b, _ := os.ReadFile(pidFile)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	// SIGKILL has been sent when Run returns; init reaping the child takes a moment.
	for range 100 {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("pid %d, a member of the stopped job's group, is still running", pid)
}

// A job that never prints a newline cannot grow hh without limit: a line is cut
// at maxLine bytes, and each piece is a line of its own. Nothing is lost.
func TestLineWriterCutsAnEndlessLine(t *testing.T) {
	var pieces []int
	var total int
	w := &lineWriter{emit: func(s string) { pieces = append(pieces, len(s)); total += len(s) }}
	chunk := make([]byte, 32<<10)
	const want = 5 * maxLine / 2
	for written := 0; written < want; written += len(chunk) {
		w.Write(chunk)
		if len(w.buf) > maxLine {
			t.Fatalf("holds %d bytes of an unfinished line, want at most %d", len(w.buf), maxLine)
		}
	}
	w.flush()
	for _, n := range pieces {
		if n > maxLine {
			t.Errorf("a piece of %d bytes, want at most %d", n, maxLine)
		}
	}
	if total != want {
		t.Errorf("%d bytes came out, want %d", total, want)
	}
	if len(pieces) < 3 {
		t.Errorf("%d pieces, want the line cut", len(pieces))
	}
}
