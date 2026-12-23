// Package runner runs a list of jobs, each an external process, all at once and
// reports how each ended. It knows nothing of Hosts, Queries or ssh: a job is a
// label and an argv.
package runner

import (
	"bytes"
	"errors"
	"os/exec"
	"sync"
)

// Job is one process to run. Label names it in output.
type Job struct {
	Label string
	Argv  []string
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
	Label  string
	Stream Stream
	Text   string
}

// Options tune Run.
type Options struct {
	// OnLine is called with each line a job prints, as soon as the line is
	// complete. Calls never overlap, so the handler can write a whole line to a
	// shared writer without a lock of its own. Nothing is truncated.
	OnLine func(Line)
}

// Result is how one job ended.
type Result struct {
	Label string
	// Status is the process's exit status.
	Status int
}

// Run starts every job at once and returns a Result per job, in job order,
// once all have ended. A process's stdin is the null device.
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
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = runOne(j, emit)
		}()
	}
	wg.Wait()
	return results
}

func runOne(j Job, emit func(Line)) Result {
	res := Result{Label: j.Label}
	stdout := &lineWriter{emit: func(s string) { emit(Line{j.Label, Stdout, s}) }}
	stderr := &lineWriter{emit: func(s string) { emit(Line{j.Label, Stderr, s}) }}
	// With Stdin nil, exec reads from the null device, so a prompt cannot wait
	// on anything.
	cmd := exec.Command(j.Argv[0], j.Argv[1:]...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	// Wait has returned, so no copy is still writing: a last line without a
	// newline is complete now.
	stdout.flush()
	stderr.flush()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.Status = ee.ExitCode()
	}
	return res
}

// lineWriter cuts what is written to it into lines and passes each to emit.
type lineWriter struct {
	emit func(string)
	buf  []byte // the start of a line whose end has not arrived
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			w.buf = append(w.buf, p...)
			break
		}
		w.buf = append(w.buf, p[:i]...)
		w.emit(string(w.buf))
		w.buf = w.buf[:0]
		p = p[i+1:]
	}
	return n, nil
}

// flush emits a last line that had no newline.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.emit(string(w.buf))
		w.buf = nil
	}
}
