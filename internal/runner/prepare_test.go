package runner

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A job is prepared when it starts, not before the first one does: the second
// job's Prepare waits for the first job's output, and fails if it is called
// before that output has arrived.
func TestPrepareRunsWhenTheJobStarts(t *testing.T) {
	first := make(chan struct{})
	var once atomic.Bool
	second := printer("b", 1)
	jobs := []Job{
		printer("a", 1),
		{Label: "b", Prepare: func() ([]string, error) {
			select {
			case <-first:
				return second.Argv, nil
			case <-time.After(3 * time.Second):
				return nil, errors.New("prepared before job a had started")
			}
		}},
	}
	results := Run(jobs, Options{Limit: 2, OnLine: func(l Line) {
		if l.Label == "a" && once.CompareAndSwap(false, true) {
			close(first)
		}
	}})
	for _, r := range results {
		if r.Kind != Succeeded {
			t.Errorf("%s: %v %q", r.Label, r.Kind, r.Reason)
		}
	}
}

// A Prepare that fails makes the job Unreachable with its message, with no
// Attempt and no retry.
func TestPrepareErrorIsUnreachableAndNotRetried(t *testing.T) {
	var calls atomic.Int32
	jobs := []Job{{Label: "a", Prepare: func() ([]string, error) {
		calls.Add(1)
		return nil, errors.New("no such address")
	}}}
	r := Run(jobs, Options{Retries: 2, RetryDelay: time.Millisecond})[0]
	if r.Kind != Unreachable || r.Reason != "no such address" || r.Attempts != 0 {
		t.Errorf("got %v %q attempts=%d", r.Kind, r.Reason, r.Attempts)
	}
	if calls.Load() != 1 {
		t.Errorf("Prepare called %d times", calls.Load())
	}
}

// A stop that arrives while a job is prepared makes it Interrupted, not
// Unreachable: what the probe said is no answer about the Host.
func TestStopWhilePreparingIsInterrupted(t *testing.T) {
	stop := make(chan struct{})
	jobs := []Job{{Label: "a", Prepare: func() ([]string, error) {
		close(stop)
		return nil, errors.New("ssh -G stopped")
	}}}
	if r := Run(jobs, Options{Stop: stop})[0]; r.Kind != Interrupted {
		t.Errorf("got %v %q", r.Kind, r.Reason)
	}
}

// Preparing is part of a job, so -m bounds it: no more than Limit jobs are
// being prepared or run at once.
func TestPrepareCountsAgainstLimit(t *testing.T) {
	var inside, most atomic.Int32
	argv := printer("x", 1).Argv
	jobs := make([]Job, 8)
	for i := range jobs {
		jobs[i] = Job{Label: "j", Prepare: func() ([]string, error) {
			n := inside.Add(1)
			defer inside.Add(-1)
			for {
				m := most.Load()
				if n <= m || most.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			return argv, nil
		}}
	}
	Run(jobs, Options{Limit: 3})
	if most.Load() > 3 {
		t.Errorf("%d jobs were prepared at once, Limit is 3", most.Load())
	}
}
