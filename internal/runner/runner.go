// Package runner runs a list of jobs, each an external process, at the same
// time up to a limit and reports how each ended. A job is a label and an argv,
// and the package does not look inside either: the caller builds them, and says
// which exit status it treats as unreachable (Options.UnreachableStatus).
package runner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// waitDelay is how long Run waits, once a process has exited or been killed,
// for a pipe of its output that has nothing to read: it lets go of a pipe that
// is still open and has been quiet for that long. A local process the child
// started (a ProxyCommand, a ControlPersist master) can hold the pipes open long
// after the child is gone. It does not limit how long Run takes to deliver what
// was read: a slow OnLine or Tee writer can take as long as it likes, and loses
// nothing.
//
// It is a variable so that a test can shorten it.
var waitDelay = 3 * time.Second

// retrySleep waits d, or until stop is closed, and reports whether the whole
// wait passed. retryJitter is the factor, 0.5 up to but not including 1.5, that
// scales each wait so that Hosts that failed together do not retry together.
//
// They are variables so that a test can look at the waits without sleeping them.
var (
	retrySleep = func(d time.Duration, stop <-chan struct{}) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
			return true
		case <-stop:
			return false
		}
	}
	retryJitter = func() float64 { return 0.5 + rand.Float64() }
)

// maxRetryDelay is the longest base wait before a retry, so that doubling it
// cannot overflow.
const maxRetryDelay = 24 * time.Hour

// Job is one process to run. Label names it in output.
type Job struct {
	Label string
	Argv  []string
	// Prepare, when set, builds Argv (resolving the Host can run ssh -G). Run
	// calls it when the job is about to start, once, and the job holds a slot
	// while it does.
	Prepare func() ([]string, error)
	// Unreachable, when set, means the job could not be built: no process is
	// started, and its Result is Unreachable with this as the Reason.
	Unreachable error
}

// Stream is one of a process's two output streams.
type Stream int

// The two streams a process prints on.
const (
	Stdout Stream = iota
	Stderr
)

// Line is one line a job printed, without its newline. The last line of a
// stream may have had none: it is still a line.
type Line struct {
	Label string
	// Job is the position of the job in the jobs given to Run. Two jobs can have
	// one Label; they never have one Job.
	Job    int
	Stream Stream
	Text   string
}

// Options tune Run.
type Options struct {
	// Limit is the most jobs running at once; they start in job order. Zero or
	// less means no limit.
	Limit int
	// OnLine is called with each line a job prints, as soon as the line is
	// complete. Calls never overlap, so the handler can write a whole line to a
	// shared writer without a lock of its own. Nothing is truncated, though a line
	// longer than a megabyte comes in pieces of that size: a handler
	// that is slow, or blocks, holds up the reading of every job's output, so
	// each job's own writes block once its pipe is full, and no line is lost.
	OnLine func(Line)
	// UnreachableStatus is an exit status the caller treats as the job having
	// been unable to do its work, not as the job failing: a process that exits
	// with it has the Result Unreachable, not Exited. Zero means no status is
	// special.
	UnreachableStatus int
	// Stop, when closed, stops the run: a job that has not started never does,
	// and each running job's process group is sent SIGTERM, then SIGKILL after
	// KillAfter. Run still waits for them. Those jobs have the Result
	// Interrupted. Nil means the run is never stopped.
	Stop <-chan struct{}
	// KillAfter is how long a stopped job's group has to end before it is sent
	// SIGKILL. Zero means three seconds.
	KillAfter time.Duration
	// Kill, when closed, ends that wait: each running job's group is sent
	// SIGKILL at once. Nil means the wait is never cut short.
	Kill <-chan struct{}
	// DiscardOutput leaves Result.Stdout and Result.Stderr empty. A caller that
	// shows every line through OnLine and never reads them sets it, so a job
	// that prints a lot does not grow memory; the lines still arrive in OnLine.
	DiscardOutput bool
	// Tee, when set, is called once for each stream of each job whose process
	// starts, with the job's position in the jobs given to Run (not its Label,
	// which two jobs can share), and a non-nil writer it returns is given every
	// byte the job writes on that stream, in the order written, with the
	// newlines it wrote (OnLine cuts lines and cannot tell "a\n" from "a"). It is
	// how a caller keeps its own bounded copy of a job's output: with
	// DiscardOutput the runner keeps none. Run may call Tee from several
	// goroutines at once; each writer is written by one goroutine, and is not
	// written again once Run returns. Off by default.
	Tee func(job int, stream Stream) io.Writer
	// Timeout, when positive, bounds each job: measured from when its process
	// starts, a job still running when it expires is killed and its Result is
	// TimedOut, with the output it had produced. Zero means no bound.
	Timeout time.Duration
	// FailFast stops the starting of jobs once a job has ended Exited,
	// Unreachable or TimedOut with its retries used up. Jobs already running
	// finish; the ones that never started have the Result Skipped. A stop still
	// wins: with Stop closed, such jobs are Interrupted.
	FailFast bool
	// Retries is how many more times a job is run after an Attempt that ended
	// Unreachable because its process exited with UnreachableStatus or could not
	// be started. Other ends are final: a Succeeded or Exited job, a TimedOut job
	// (the process may already have done its work), and a job that was never built
	// (Job.Unreachable). A job keeps its slot while it waits to be run again. Zero
	// means no retry.
	Retries int
	// RetryDelay is the wait before the first retry. It doubles with each retry
	// and is scaled by a random factor from 0.5 to 1.5. A stop ends the wait.
	RetryDelay time.Duration
	// OnRetry is called, before the wait, when a job is about to be run again.
	// Calls never overlap with each other or with OnLine's.
	OnRetry func(Retry)
	// Report, when a value is received on it, makes Run call OnReport once with
	// where the jobs stand, and go on. A report asked for while OnReport is
	// running waits for it.
	Report <-chan struct{}
	// OnReport is called from a goroutine of Run's own, never at the same time as
	// itself.
	OnReport func(Report)
}

// Report is where the jobs of a run stand at one moment.
type Report struct {
	// Pending jobs have not started; Finished jobs have their Result, Failed
	// counts the Finished ones that did not succeed.
	Pending, Finished, Failed int
	// Active is a job that is running, or waiting to be run again, in job order.
	Active []Active
}

// Active is one running job in a Report.
type Active struct {
	Label string
	// Attempt is the number of the Attempt now running, from 1.
	Attempt int
	// Elapsed is the time since the job's first Attempt started.
	Elapsed time.Duration
}

// Retry says that a job is about to be run again.
type Retry struct {
	Label string
	// Job is the position of the job in the jobs given to Run.
	Job int
	// N is the number of this retry, from 1, and Of is Options.Retries.
	N, Of int
	// Status is the exit status that ended the Attempt before; Reason is why its
	// process could not be started when it was not.
	Status int
	Reason string
}

// Kind is how a job ended.
type Kind int

// The ways a job ends.
const (
	Succeeded Kind = iota // the process exited 0
	Exited                // the process exited non-zero, or was killed

	// Unreachable is a job that was not built (Job.Unreachable), that exited
	// with Options.UnreachableStatus, or whose process could not be started.
	Unreachable

	TimedOut // the process was still running when Options.Timeout expired

	// Interrupted is a job that was running when the run was stopped
	// (Options.Stop), or had not started.
	Interrupted

	// Skipped is a job that never started because Options.FailFast stopped the
	// run after another job failed. It is not a failure by itself.
	Skipped
)

// Result is how one job ended.
type Result struct {
	Label string
	Kind  Kind
	// Status is the process's exit status; -1 when a signal ended it.
	Status int
	// Reason says more where the Kind and Status do not: why a process could not
	// be started or a job was not built, or the signal that ended a process.
	Reason string
	// Attempts is how many times the job's process was run: 1, or more when
	// Options.Retries made another Attempt. It is 0 for a job that was never run.
	// Stdout and Stderr, and the Kind and Status, are the last Attempt's.
	Attempts int
	// Stdout and Stderr are everything the job printed, on each stream; empty
	// when Options.DiscardOutput is set.
	Stdout, Stderr []byte
}

// progress is what a Report is made of: where each job stands. It is written by
// the job's goroutine and read when a report is asked for.
type progress struct {
	mu      sync.Mutex
	jobs    []Job
	started []time.Time // zero until the job's first Attempt starts
	attempt []int
	done    []bool
	failed  []bool
}

func newProgress(jobs []Job) *progress {
	n := len(jobs)
	return &progress{jobs: jobs, started: make([]time.Time, n), attempt: make([]int, n), done: make([]bool, n), failed: make([]bool, n)}
}

func (p *progress) attemptStarted(i, n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started[i].IsZero() {
		p.started[i] = time.Now()
	}
	p.attempt[i] = n
}

func (p *progress) ended(i int, k Kind) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done[i], p.failed[i] = true, k != Succeeded
}

func (p *progress) report() Report {
	p.mu.Lock()
	defer p.mu.Unlock()
	var r Report
	now := time.Now()
	for i, j := range p.jobs {
		switch {
		case p.done[i]:
			r.Finished++
			if p.failed[i] {
				r.Failed++
			}
		case p.started[i].IsZero():
			r.Pending++
		default:
			r.Active = append(r.Active, Active{Label: j.Label, Attempt: p.attempt[i], Elapsed: now.Sub(p.started[i])})
		}
	}
	return r
}

// Run starts the jobs, at most opts.Limit at a time, and returns a Result per
// job, in job order, once all have ended. A process's stdin is the null device.
func Run(jobs []Job, opts Options) []Result {
	results := make([]Result, len(jobs))
	var mu sync.Mutex // serializes OnLine
	emit := func(l Line) {
		if opts.OnLine == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		opts.OnLine(l)
	}
	announce := func(r Retry) {
		if opts.OnRetry == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		opts.OnRetry(r)
	}
	var slots chan struct{} // a job holds one while it runs
	if opts.Limit > 0 {
		slots = make(chan struct{}, opts.Limit)
	}
	prog := newProgress(jobs)
	if opts.Report != nil && opts.OnReport != nil {
		quit := make(chan struct{})
		defer close(quit)
		go func() {
			for {
				select {
				case <-opts.Report:
					opts.OnReport(prog.report())
				case <-quit:
					return
				}
			}
		}()
	}
	var wg sync.WaitGroup
	// failed is closed by the first job to fail when FailFast is set; it is nil,
	// and never ready, otherwise.
	var failed chan struct{}
	var failOnce sync.Once
	if opts.FailFast {
		failed = make(chan struct{})
	}
	for i, j := range jobs {
		if slots != nil {
			select {
			case slots <- struct{}{}:
			case <-opts.Stop:
			case <-failed:
			}
		}
		// This job and the ones after it never start. A stop comes first.
		never := func(kind Kind) {
			// The running jobs are waited for first, and a stop that comes while
			// they end still wins over the Skipped that FailFast decided on.
			wg.Wait()
			if kind == Skipped {
				select {
				case <-opts.Stop:
					kind = Interrupted
				default:
				}
			}
			for k := i; k < len(jobs); k++ {
				results[k] = Result{Label: jobs[k].Label, Kind: kind}
			}
		}
		select {
		case <-opts.Stop:
			never(Interrupted)
			return results
		default:
		}
		select {
		case <-failed:
			never(Skipped)
			return results
		default:
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = prepareAndRun(i, j, opts, emit, announce, prog)
			prog.ended(i, results[i].Kind)
			// Closed before the slot is given up, so the job waiting for it sees it.
			if k := results[i].Kind; opts.FailFast && (k == Exited || k == Unreachable || k == TimedOut) {
				failOnce.Do(func() { close(failed) })
			}
			if slots != nil {
				<-slots
			}
		}()
	}
	wg.Wait()
	return results
}

// prepareAndRun prepares the job, if it has a Prepare, and runs it. A Prepare
// that fails makes the job Unreachable, unless a stop came, which makes it
// Interrupted: what a stopped probe said is no answer about the Host.
func prepareAndRun(i int, j Job, opts Options, emit func(Line), announce func(Retry), prog *progress) Result {
	if j.Prepare != nil {
		argv, err := j.Prepare()
		switch {
		case err == nil:
			j.Argv = argv
		case isClosed(opts.Stop):
			return Result{Label: j.Label, Kind: Interrupted}
		default:
			j.Unreachable = err
		}
	}
	return runWithRetries(i, j, opts, emit, announce, prog)
}

// isClosed reports whether ch is closed; a nil channel never is.
func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// runWithRetries runs the job, and runs it again while Options.Retries allows
// and the last Attempt could not reach its Host.
func runWithRetries(i int, j Job, opts Options, emit func(Line), announce func(Retry), prog *progress) Result {
	for attempt := 1; ; attempt++ {
		prog.attemptStarted(i, attempt)
		res := runOne(i, j, opts, emit)
		res.Attempts = attempt
		if j.Unreachable != nil {
			res.Attempts = 0
		}
		if res.Kind != Unreachable || j.Unreachable != nil || attempt > opts.Retries {
			return res
		}
		announce(Retry{Label: j.Label, Job: i, N: attempt, Of: opts.Retries, Status: res.Status, Reason: res.Reason})
		// The doubling is capped so that a long RetryDelay cannot overflow a Duration.
		wait := min(opts.RetryDelay, maxRetryDelay>>min(attempt-1, 20)) << min(attempt-1, 20)
		wait = time.Duration(float64(wait) * retryJitter())
		if !retrySleep(wait, opts.Stop) {
			res.Kind, res.Reason = Interrupted, ""
			return res
		}
	}
}

func runOne(i int, j Job, opts Options, emit func(Line)) Result {
	res := Result{Label: j.Label}
	if j.Unreachable != nil {
		res.Kind, res.Reason = Unreachable, j.Unreachable.Error()
		return res
	}
	var out, errOut bytes.Buffer
	stdout := &lineWriter{emit: func(s string) { emit(Line{Label: j.Label, Job: i, Stream: Stdout, Text: s}) }}
	stderr := &lineWriter{emit: func(s string) { emit(Line{Label: j.Label, Job: i, Stream: Stderr, Text: s}) }}
	ctx := context.Background()
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	// With Stdin nil, exec reads from the null device, so a prompt cannot wait
	// on anything. When ctx is done, runInOwnGroup kills the process's group:
	// exec.CommandContext would kill only the process. ctx is bounded by the
	// timeout alone; runInOwnGroup says whether it killed the job for the timeout
	// (timedOut) or for Options.Stop (stopped).
	cmd := exec.Command(j.Argv[0], j.Argv[1:]...)
	// Each stream is copied to every writer in outs, which is empty when
	// nothing wants it: exec then sends it to the null device.
	var outs, errs []io.Writer
	if !opts.DiscardOutput {
		outs, errs = append(outs, &out), append(errs, &errOut)
	}
	if opts.OnLine != nil {
		// Cutting lines buffers a line until its end arrives, which is wasted
		// on a caller with no handler.
		outs, errs = append(outs, stdout), append(errs, stderr)
	}
	if opts.Tee != nil {
		if w := opts.Tee(i, Stdout); w != nil {
			outs = append(outs, w)
		}
		if w := opts.Tee(i, Stderr); w != nil {
			errs = append(errs, w)
		}
	}
	// The runner reads each stream from a pipe of its own (see drain), so a
	// consumer that is slow to take the output never loses any of it.
	var drains []*drain
	var err error
	if w := multiWriter(outs); w != nil {
		var d *drain
		if d, err = newDrain(w); err == nil {
			drains, cmd.Stdout = append(drains, d), d.w
		}
	}
	if w := multiWriter(errs); w != nil && err == nil {
		var d *drain
		if d, err = newDrain(w); err == nil {
			drains, cmd.Stderr = append(drains, d), d.w
		}
	}
	var stopped, timedOut bool
	if err == nil {
		stopped, timedOut, err = runInOwnGroup(ctx, cmd, opts)
	}
	if cmd.Process != nil && len(drains) > 0 {
		defer watchSurvivors(ctx, cmd.Process.Pid, opts, drains)()
	}
	// Once the process has ended, a pipe that stays open with nothing to read is
	// let go after waitDelay; what is already in it is still all delivered.
	for _, d := range drains {
		d.jobEnded()
	}
	for _, d := range drains {
		d.wait()
	}
	// The process has ended and no copy is still writing: a last line without a
	// newline is complete now.
	stdout.flush()
	stderr.flush()
	res.Stdout, res.Stderr = out.Bytes(), errOut.Bytes()

	var ee *exec.ExitError
	switch {
	case stopped:
		res.Kind = Interrupted
	case err == nil:
		res.Kind = Succeeded
	case timedOut:
		res.Kind, res.Status = TimedOut, -1
		res.Reason = "timed out after " + shortDuration(opts.Timeout)
	case errors.As(err, &ee):
		res.Status = ee.ExitCode()
		res.Kind = Exited
		if opts.UnreachableStatus != 0 && res.Status == opts.UnreachableStatus {
			res.Kind = Unreachable
		}
		if res.Status < 0 {
			res.Reason = ee.String()
		}
	default:
		// The process never ran: the program is missing, or could not be started.
		res.Kind, res.Reason = Unreachable, err.Error()
	}
	return res
}

// multiWriter is a writer that writes to every writer in ws; nil when ws is empty.
func multiWriter(ws []io.Writer) io.Writer {
	switch len(ws) {
	case 0:
		return nil
	case 1:
		return ws[0]
	}
	return io.MultiWriter(ws...)
}

// maxLine is the most bytes of one line lineWriter holds; a longer line comes
// out in pieces of this size.
const maxLine = 1 << 20

// lineWriter cuts what is written to it into lines and passes each to emit.
type lineWriter struct {
	emit func(string)
	buf  []byte // the start of a line whose end has not arrived; at most maxLine bytes
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			w.buf = append(w.buf, p...)
			w.cut()
			break
		}
		w.buf = append(w.buf, p[:i]...)
		w.cut()
		w.emit(string(w.buf))
		w.buf = w.buf[:0]
		p = p[i+1:]
	}
	return n, nil
}

// cut emits the first maxLine bytes of a line that is longer, as a line of its
// own, until at most maxLine bytes are left: a Host that prints without ever
// ending a line cannot grow hh's memory without limit.
//
// The cut is made between characters when the output is UTF-8: a piece that
// ended inside a character would be unreadable, and so would the next. Output
// that is not UTF-8 is cut at maxLine.
func (w *lineWriter) cut() {
	for len(w.buf) > maxLine {
		at := maxLine
		// buf[at] starts what is left; back up to where a character starts, which
		// is at most utf8.UTFMax-1 bytes back in valid UTF-8.
		for back := 0; back < utf8.UTFMax-1 && at > 0 && !utf8.RuneStart(w.buf[at]); back++ {
			at--
		}
		if !utf8.RuneStart(w.buf[at]) || at == 0 {
			at = maxLine // not UTF-8
		}
		w.emit(string(w.buf[:at]))
		w.buf = append(w.buf[:0], w.buf[at:]...)
	}
}

// flush emits a last line that had no newline.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.emit(string(w.buf))
		w.buf = nil
	}
}

// shortDuration is d as a person would write it: 2m, not 2m0s.
func shortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
