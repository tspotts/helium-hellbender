package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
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
		// Stop the run when the script has written the pid, or after 5s, so that a
		// script that never does is a failure below and not a hang.
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if b, _ := os.ReadFile(pidFile); strings.HasSuffix(string(b), "\n") {
				break
			}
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

// A job can pass Run's stop check and be stopped before its process starts. The
// process must not start then: ssh would run the Remote command after Ctrl-C.
func TestAStopBeforeTheProcessStartsStartsNothing(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	stop := make(chan struct{})
	close(stop)
	cmd := exec.Command("sh", "-c", "touch "+marker)
	stopped, timedOut, err := runInOwnGroup(context.Background(), cmd, Options{Stop: stop})
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Error("the process ran although the run was already stopped")
	}
	if !stopped || timedOut || err != nil {
		t.Errorf("stopped=%v timedOut=%v err=%v, want stopped and nothing else", stopped, timedOut, err)
	}
}

// A line that is cut where it is too long is cut between characters: a piece
// that ends inside a multi-byte character is not valid UTF-8, and neither is the
// piece that begins with the rest of it.
func TestLineWriterCutsBetweenCharacters(t *testing.T) {
	var pieces []string
	w := &lineWriter{emit: func(s string) { pieces = append(pieces, s) }}
	line := strings.Repeat("a", maxLine-1) + "€" + "tail"
	w.Write([]byte(line + "\n"))
	if len(pieces) < 2 {
		t.Fatalf("%d piece(s), want the line cut", len(pieces))
	}
	for i, p := range pieces {
		if !utf8.ValidString(p) {
			t.Errorf("piece %d is not valid UTF-8", i)
		}
		if len(p) > maxLine {
			t.Errorf("piece %d has %d bytes, want at most %d", i, len(p), maxLine)
		}
	}
	if got := strings.Join(pieces, ""); got != line {
		t.Error("the pieces do not add up to the line")
	}
}

// A background process that outlived the job and still prints holds the job's
// pipes open and keeps them busy, so the idle limit never runs out. The second
// signal (Kill) ends Run all the same.
func TestKillEndsRunWhenAChattyProcessHoldsThePipe(t *testing.T) {
	// Kill once the chatty process has printed, which is when it holds the pipe.
	kill := make(chan struct{})
	var printed sync.Once
	done := make(chan []Result, 1)
	go func() {
		done <- Run([]Job{{Label: "a", Argv: []string{"sh", "-c", "(while :; do echo x; sleep 0.05; done) & exit 0"}}},
			Options{OnLine: func(Line) { printed.Do(func() { close(kill) }) }, DiscardOutput: true, Kill: kill})
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run was still waiting for a chatty process 10s after the kill")
	}
}

// The timeout bounds the job, and so the output of a process that left its
// group (setsid) and prints on: Run lets go of the pipe waitDelay after it.
func TestTimeoutEndsRunWhenAProcessOutsideTheGroupKeepsPrinting(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl not installed")
	}
	old := waitDelay
	waitDelay = 300 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	script := `perl -MPOSIX -e 'POSIX::setsid(); exec "sh","-c","while :; do echo x; sleep 0.05; done"' & sleep 5`
	done := make(chan []Result, 1)
	go func() {
		done <- Run([]Job{{Label: "a", Argv: []string{"sh", "-c", script}}},
			Options{OnLine: func(Line) {}, DiscardOutput: true, Timeout: 500 * time.Millisecond})
	}()
	select {
	case r := <-done:
		if r[0].Kind != TimedOut {
			t.Errorf("Kind = %v, want TimedOut", r[0].Kind)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run was still waiting 10s after a 0.5s timeout")
	}
}
