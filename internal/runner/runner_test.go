package runner

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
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

// A job whose process exits with Options.UnreachableStatus is run again, up to
// Options.Retries more times, and each wait is double the one before, scaled by
// the jitter (here fixed at 1). The wait is not slept for real: the test
// replaces the sleeping and reads what was asked for.
func TestRetryDelayDoublesWithEachRetry(t *testing.T) {
	var waits []time.Duration
	defer func(s func(time.Duration, <-chan struct{}) bool, j func() float64) { retrySleep, retryJitter = s, j }(retrySleep, retryJitter)
	retrySleep = func(d time.Duration, _ <-chan struct{}) bool { waits = append(waits, d); return true }
	retryJitter = func() float64 { return 1 }

	var retries []Retry
	job := Job{Label: "a", Argv: []string{"sh", "-c", "exit 255"}}
	got := Run([]Job{job}, Options{UnreachableStatus: 255, Retries: 3, RetryDelay: 100 * time.Millisecond, OnRetry: func(r Retry) { retries = append(retries, r) }})[0]

	if want := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond}; !slices.Equal(waits, want) {
		t.Errorf("waits = %v, want %v", waits, want)
	}
	if got.Kind != Unreachable || got.Attempts != 4 {
		t.Errorf("kind %d after %d attempts, want Unreachable after 4", got.Kind, got.Attempts)
	}
	if len(retries) != 3 || retries[1] != (Retry{Job: 0, Label: "a", N: 2, Of: 3, Status: 255}) {
		t.Errorf("retries = %+v", retries)
	}
}

// A process that cannot be started is retried too; a job that was never built
// (no Address) and a process that exited with another status are not.
func TestOnlyAFailureToRunIsRetried(t *testing.T) {
	defer func(s func(time.Duration, <-chan struct{}) bool) { retrySleep = s }(retrySleep)
	retrySleep = func(time.Duration, <-chan struct{}) bool { return true }
	results := Run([]Job{
		{Label: "missing", Argv: []string{"/nonexistent/program"}},
		{Label: "unbuilt", Unreachable: errors.New("no Address")},
		{Label: "exit1", Argv: []string{"sh", "-c", "exit 1"}},
		{Label: "ok", Argv: []string{"true"}},
	}, Options{UnreachableStatus: 255, Retries: 2, RetryDelay: time.Millisecond})
	for i, want := range []int{3, 0, 1, 1} {
		if results[i].Attempts != want {
			t.Errorf("%s: %d attempts, want %d", results[i].Label, results[i].Attempts, want)
		}
	}
}

// The jitter scales a wait by 0.5 to 1.5.
func TestRetryJitterStaysBetweenHalfAndOneAndAHalf(t *testing.T) {
	for range 1000 {
		if j := retryJitter(); j < 0.5 || j >= 1.5 {
			t.Fatalf("jitter %v is outside [0.5, 1.5)", j)
		}
	}
}

// With Options.FailFast, a job that fails (here, exits 1) ends the starting of
// jobs: with one slot the rest are Skipped, which is not Interrupted. Without a
// failure every job runs.
func TestFailFastSkipsTheJobsAfterAFailure(t *testing.T) {
	jobs := []Job{printer("a", 1), {Label: "b", Argv: []string{"sh", "-c", "exit 1"}}, printer("c", 1), printer("d", 1)}
	got := Run(jobs, Options{Limit: 1, FailFast: true})
	for i, want := range []Kind{Succeeded, Exited, Skipped, Skipped} {
		if got[i].Kind != want {
			t.Errorf("%s: kind %d, want %d", got[i].Label, got[i].Kind, want)
		}
	}
	if got[2].Attempts != 0 {
		t.Errorf("a Skipped job has %d attempts", got[2].Attempts)
	}
	for _, r := range Run([]Job{printer("a", 1), printer("b", 1)}, Options{Limit: 1, FailFast: true}) {
		if r.Kind != Succeeded {
			t.Errorf("%s: kind %d without a failure", r.Label, r.Kind)
		}
	}
}

// A stop beats FailFast: the jobs that never started are Interrupted.
func TestStopBeatsFailFast(t *testing.T) {
	stop := make(chan struct{})
	close(stop)
	for _, r := range Run([]Job{printer("a", 1), printer("b", 1)}, Options{Limit: 1, FailFast: true, Stop: stop}) {
		if r.Kind != Interrupted {
			t.Errorf("%s: kind %d, want Interrupted", r.Label, r.Kind)
		}
	}
}

// A value sent on Options.Report makes the runner call OnReport with where the
// jobs stand, and the run is not disturbed. Two jobs wait on a file the test
// creates, so the snapshot is of a known state: one running, one pending (Limit
// 1), none finished.
func TestReportSaysWhereTheJobsStand(t *testing.T) {
	gate := t.TempDir() + "/gate"
	slow := Job{Label: "slow", Argv: []string{"sh", "-c", "while [ ! -e " + gate + " ]; do sleep 0.05; done"}}
	report := make(chan struct{}, 1)
	got := make(chan Report, 1)
	done := make(chan []Result)
	go func() {
		done <- Run([]Job{slow, printer("later", 1)}, Options{Limit: 1, Report: report, OnReport: func(r Report) { got <- r }})
	}()
	var r Report
	for deadline := time.Now().Add(20 * time.Second); ; {
		select {
		case report <- struct{}{}:
		default:
		}
		select {
		case r = <-got:
		case <-time.After(50 * time.Millisecond):
			if time.Now().After(deadline) {
				t.Fatal("no report")
			}
			continue
		}
		if len(r.Active) == 1 { // the job has started
			break
		}
	}
	if err := os.WriteFile(gate, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	results := <-done
	if r.Pending != 1 || r.Finished != 0 || r.Failed != 0 || r.Active[0].Label != "slow" || r.Active[0].Attempt != 1 {
		t.Errorf("report = %+v", r)
	}
	if results[0].Kind != Succeeded || results[1].Kind != Succeeded {
		t.Errorf("the run was disturbed: %+v", results)
	}
}

// A stop that comes while a running job is still being waited for, after
// FailFast has decided the unstarted jobs are skipped, makes them Interrupted:
// a signal wins. With two slots, "a" fails at once, "b" runs until stopped and
// "c" is waiting for a slot when "a" ends. The test stops the run once "a" has
// printed and its failure has had time to be seen.
func TestStopAfterFailFastDecidedStillMakesUnstartedJobsInterrupted(t *testing.T) {
	gate := t.TempDir() + "/gate"
	a := Job{Label: "a", Argv: []string{"sh", "-c", "echo failing; exit 1"}}
	b := Job{Label: "b", Argv: []string{"sh", "-c", "while [ ! -e " + gate + " ]; do sleep 0.05; done"}}
	stop := make(chan struct{})
	failed := make(chan struct{})
	var once sync.Once
	done := make(chan []Result)
	go func() {
		done <- Run([]Job{a, b, printer("c", 1)}, Options{
			Limit: 2, FailFast: true, Stop: stop, KillAfter: time.Second,
			OnLine: func(Line) { once.Do(func() { close(failed) }) },
		})
	}()
	<-failed
	time.Sleep(300 * time.Millisecond) // the failure is seen, and "c" is skipped for now
	close(stop)
	results := <-done
	for i, want := range []Kind{Exited, Interrupted, Interrupted} {
		if results[i].Kind != want {
			t.Errorf("%s: kind %d, want %d", results[i].Label, results[i].Kind, want)
		}
	}
}
