package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// shortenWaitDelay makes the delay a held pipe is given short for one test. The
// tests of this package do not run in parallel, so nothing else reads it.
func shortenWaitDelay(t *testing.T) time.Duration {
	t.Helper()
	old := waitDelay
	waitDelay = 150 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	return waitDelay
}

// A consumer that stops reading for longer than waitDelay (a pager, a paused
// terminal, a slow disk) must not cost a job its output: the delay is for a
// pipe that is held open with nothing in it, not for hh being slow to write.
//
// The job prints one line and waits until OnLine is stuck on it, so the runner
// has read that line and no more; then it prints 150 more lines (a few KB, so
// they fit in the pipe whatever its size) and exits. When it has exited, its
// lines sit unread in the pipe, and OnLine stays stuck for ten times the delay.
func TestSlowOnLineLosesNoOutputOfAJobThatHasExited(t *testing.T) {
	delay := shortenWaitDelay(t)
	ready := filepath.Join(t.TempDir(), "ready")
	// The wait is bounded, so a handler that never gets the first line cannot hang the test.
	script := `echo first; n=0; while [ ! -f "$1" ] && [ "$n" -lt 500 ]; do sleep 0.02; n=$((n + 1)); done
i=0; while [ "$i" -lt 150 ]; do echo "line $i padding padding padding padding"; i=$((i + 1)); done`
	job := Job{Label: "j", Argv: []string{"sh", "-c", script, "sh", ready}}

	var got []string
	results := Run([]Job{job}, Options{OnLine: func(l Line) {
		if l.Text == "first" {
			if err := os.WriteFile(ready, nil, 0o600); err != nil {
				t.Error(err)
			}
			time.Sleep(10 * delay)
		}
		got = append(got, l.Text)
	}})

	want := []string{"first"}
	for i := range 150 {
		want = append(want, fmt.Sprintf("line %d padding padding padding padding", i))
	}
	if !slices.Equal(got, want) {
		t.Errorf("OnLine got %d lines, want %d (the first %q)", len(got), len(want), got[:min(len(got), 3)])
	}
	if r := results[0]; r.Kind != Succeeded {
		t.Errorf("Result = %+v, want it to succeed", r)
	}
}

// A job that exits while a process it started still holds its output pipes
// (a ProxyCommand, a ControlPersist master) does not hold Run up: it is let go
// after the delay, its Result is its exit status, and the output it printed is
// kept. The leftover here is a sleep, and its pid is the job's first line, so
// the test can end it.
func TestAJobEndedWhileAProcessHoldsItsPipesKeepsItsExitStatusAndOutput(t *testing.T) {
	shortenWaitDelay(t)
	job := Job{Label: "j", Argv: []string{"sh", "-c", "sleep 45 & echo $!; echo out; echo err >&2; exit 3"}}
	results := Run([]Job{job}, Options{})
	r := results[0]
	if pid, err := strconv.Atoi(strings.SplitN(string(r.Stdout), "\n", 2)[0]); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	} else {
		t.Errorf("the job's stdout %q does not start with the pid of its sleep", r.Stdout)
	}
	if r.Kind != Exited || r.Status != 3 {
		t.Errorf("Result = kind %d, status %d, reason %q, want Exited with status 3", r.Kind, r.Status, r.Reason)
	}
	_, out, _ := strings.Cut(string(r.Stdout), "\n")
	if out != "out\n" || string(r.Stderr) != "err\n" {
		t.Errorf("output after the pid: stdout %q, stderr %q, want %q and %q", out, r.Stderr, "out\n", "err\n")
	}
}

// While the consumer is stalled the runner stops reading, so the job's own
// writes block once the pipe is full: hh holds a buffer of the output, not as
// much as the job has to say. The job prints 8 MB, far more than a pipe holds,
// and marks the file "done" when it has written it all; while OnLine is stuck on
// its first line the job must not get that far. Nothing is lost when OnLine
// goes on.
func TestStalledOnLineBlocksTheJobInsteadOfBufferingItsOutput(t *testing.T) {
	const total = 8_000_000
	done := filepath.Join(t.TempDir(), "done")
	script := `echo first; head -c 8000000 /dev/zero | tr '\0' x | fold -w 99; touch "$1"`
	job := Job{Label: "j", Argv: []string{"sh", "-c", script, "sh", done}}

	var delivered int
	Run([]Job{job}, Options{DiscardOutput: true, OnLine: func(l Line) {
		if l.Text == "first" {
			time.Sleep(300 * time.Millisecond)
			if _, err := os.Stat(done); err == nil {
				t.Error("the job wrote all 8 MB while OnLine was stuck, so the output was buffered")
			}
			return
		}
		delivered += len(l.Text)
	}})
	if delivered != total {
		t.Errorf("OnLine got %d bytes of text, want %d", delivered, total)
	}
	if _, err := os.Stat(done); err != nil {
		t.Errorf("the job did not finish: %v", err)
	}
}
