package runner

import (
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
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
