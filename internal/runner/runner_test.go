package runner

import (
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// printer is a job whose process prints n lines.
func printer(label string, n int) Job {
	script := `i=0; while [ "$i" -lt "$1" ]; do echo "line $i"; i=$((i + 1)); done`
	return Job{Label: label, Argv: []string{"sh", "-c", script, "sh", strconv.Itoa(n)}}
}

// Options.OnLine promises that calls never overlap, so a handler can write a
// whole line to a shared writer without a lock of its own. The handler here
// yields while it is inside, which gives every call that could overlap it the
// chance to, and counts those that did. It times nothing: the yields are a
// fixed number, not a wait.
//
// The end-to-end test of line mode cannot see this on its own: hh writes each
// line with one Write, and on macOS one Write to a pipe stays whole however long
// it is, so that test passes without the serializing here.
func TestOnLineCallsNeverOverlap(t *testing.T) {
	const jobCount, perJob = 20, 50
	jobs := make([]Job, jobCount)
	for i := range jobs {
		jobs[i] = printer("job-"+strconv.Itoa(i), perJob)
	}
	var inside, overlapped, delivered atomic.Int32
	results := Run(jobs, Options{OnLine: func(Line) {
		if inside.Add(1) > 1 {
			overlapped.Add(1)
		}
		delivered.Add(1)
		for range 200 {
			runtime.Gosched()
		}
		inside.Add(-1)
	}})
	for _, r := range results {
		if r.Kind != Succeeded {
			t.Errorf("%s: kind %d, reason %q", r.Label, r.Kind, r.Reason)
		}
	}
	if got := delivered.Load(); got != jobCount*perJob {
		t.Errorf("OnLine was called %d times, want %d", got, jobCount*perJob)
	}
	if got := overlapped.Load(); got != 0 {
		t.Errorf("%d calls of OnLine began while another was still running", got)
	}
}

// A job still running when Options.Timeout expires is killed, and its Result is
// TimedOut with the output it had printed on each stream. A job that ends in
// time is not touched. The process hangs by becoming sleep, so killing it closes
// its output; the bound is far from the timeout, so only a run that waited for
// the sleep fails it.
func TestTimeoutKillsAJobAndKeepsItsOutput(t *testing.T) {
	hung := Job{Label: "hung", Argv: []string{"sh", "-c", "echo partial; echo oops >&2; exec sleep 30"}}
	start := time.Now()
	results := Run([]Job{hung, printer("quick", 2)}, Options{Timeout: 2 * time.Second})
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Errorf("Run took %v, so it waited for the hung job's 30s sleep", elapsed)
	}
	got := results[0]
	if got.Kind != TimedOut || got.Reason != "timed out after 2s" {
		t.Errorf("hung job: kind %d, reason %q, want TimedOut after 2s", got.Kind, got.Reason)
	}
	if string(got.Stdout) != "partial\n" || string(got.Stderr) != "oops\n" {
		t.Errorf("hung job's output: stdout %q, stderr %q", got.Stdout, got.Stderr)
	}
	if quick := results[1]; quick.Kind != Succeeded || string(quick.Stdout) != "line 0\nline 1\n" {
		t.Errorf("quick job: kind %d, stdout %q", quick.Kind, quick.Stdout)
	}
}

// A job's timeout kills the whole process group, not only the process: a child
// the job started (an ssh's ProxyCommand, a script's sleep) would otherwise
// outlive it. The shell here does not exec its sleep, so a kill of the shell's
// pid alone leaves the sleep running; the job prints the sleep's pid so the
// test can look for it.
func TestTimeoutKillsTheChildrenOfAJob(t *testing.T) {
	job := Job{Label: "hung", Argv: []string{"sh", "-c", "sleep 30 & echo $!; wait"}}
	got := Run([]Job{job}, Options{Timeout: time.Second})[0]
	if got.Kind != TimedOut {
		t.Fatalf("kind %d, reason %q, want TimedOut", got.Kind, got.Reason)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(got.Stdout)))
	if err != nil {
		t.Fatalf("the job's stdout %q is not the pid of its sleep: %v", got.Stdout, err)
	}
	// The sleep is gone once it is not a process any more (a killed one is a
	// zombie until its new parent reaps it).
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("the job's sleep (pid %d) was still running 5s after its job timed out", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A timeout is written the way a person types it.
func TestTimedOutReasonShortensTheDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second:               "30s",
		2 * time.Minute:                "2m",
		90 * time.Second:               "1m30s",
		time.Hour:                      "1h",
		time.Hour + 30*time.Minute:     "1h30m",
		1500 * time.Millisecond:        "1.5s",
		10*time.Minute + 5*time.Second: "10m5s",
	} {
		if got := shortDuration(d); got != want {
			t.Errorf("shortDuration(%v) = %q, want %q", d, got, want)
		}
	}
}
