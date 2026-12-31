package cli

import (
	"bytes"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// execStop is how an Exec ends early. A signal (Ctrl-C, SIGTERM, SIGHUP) stops
// it, so that hh can print what finished and exit 130; a second signal while hh
// waits for the children ends the wait for them to exit and kills them. A stdout
// whose reader has gone away (hh exec ... | head -1) stops it too, and hh exits 1.
type execStop struct {
	// stop is closed when the run should end; the runner stops its children.
	stop     chan struct{}
	stopOnce sync.Once
	// kill is closed when the children should be killed without more waiting.
	kill     chan struct{}
	killOnce sync.Once
	// signaled is set when a signal asked for the stop; gone is the name of the
	// stream a write to failed. Both can be set: Ctrl-C in a pipeline ends the reader too.
	signaled atomic.Bool
	gone     atomic.Pointer[string]
	// report receives a value for each status signal (SIGUSR1, SIGINFO); a
	// request that comes while one is waiting is the same request.
	report chan struct{}
}

func newExecStop() *execStop {
	return &execStop{stop: make(chan struct{}), kill: make(chan struct{}), report: make(chan struct{}, 1)}
}

// requestStop ends the run, and reports whether it was the first to ask.
func (s *execStop) requestStop() (first bool) {
	s.stopOnce.Do(func() {
		close(s.stop)
		first = true
	})
	return first
}

func (s *execStop) requestKill() {
	s.killOnce.Do(func() { close(s.kill) })
}

// watchSignals stops the run on SIGINT, SIGTERM or SIGHUP until release is
// called. A second signal kills the children.
//
// It also handles SIGPIPE. Without a handler Go ends hh on a write to a closed
// stdout or stderr, and the children, each in a group of its own, would keep
// running. With one, such a write fails with an error instead.
func (s *execStop) watchSignals() (release func()) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	pipe := make(chan os.Signal, 1) // never read: the failed write is what stops the run
	signal.Notify(pipe, syscall.SIGPIPE)
	// SIGUSR1 would end hh if nothing handled it, so it is handled from the start.
	status := make(chan os.Signal, 1)
	signal.Notify(status, statusSignals...)
	done := make(chan struct{})
	go func() {
		// The second signal kills, whoever stopped the run first: a closed stdout
		// has stopped it too, and the first Ctrl-C after that is still a first.
		received := 0
		for {
			select {
			case <-status:
				select {
				case s.report <- struct{}{}:
				default:
				}
			case <-sigs:
				s.signaled.Store(true)
				s.requestStop()
				if received++; received > 1 {
					s.requestKill()
				}
			case <-done:
				return
			}
		}
	}()
	return func() {
		signal.Stop(sigs)
		signal.Stop(pipe)
		signal.Stop(status)
		close(done)
	}
}

// closedStream is the name of the stream whose write failed, or "".
func (s *execStop) closedStream() string {
	if n := s.gone.Load(); n != nil {
		return *n
	}
	return ""
}

// killWriteWait is how long a write that is in progress when the children are
// to be killed (a second signal) has to finish before it is given up on.
const killWriteWait = 500 * time.Millisecond

// guardOutput returns w, named for what is said when it fails (stdout or
// stderr), except that a failed write to it stops the run.
//
// A reader that is alive and has stopped reading blocks a write for good, and
// hh must still be able to exit. After the second signal a write has
// killWriteWait to finish, the summary of an interrupted run among them; one
// that has not is abandoned, and so is everything written after it.
func (s *execStop) guardOutput(w io.Writer, name string) io.Writer {
	return &stopOnWriteError{w: w, s: s, name: name}
}

type stopOnWriteError struct {
	w         io.Writer
	s         *execStop
	name      string
	abandoned atomic.Bool // a write did not finish after the kill; the reader is not reading
}

// Unwrap is the writer that is guarded; isTerminal looks through it, so that
// guarding stdout does not make a terminal look like a pipe.
func (g *stopOnWriteError) Unwrap() io.Writer { return g.w }

type writeResult struct {
	n   int
	err error
}

func (g *stopOnWriteError) Write(p []byte) (int, error) {
	if g.abandoned.Load() {
		return len(p), nil
	}
	done := make(chan writeResult, 1)
	// The write runs on its own goroutine so that the kill can end the wait for
	// it; a write that stays blocked is left behind, and ends with the process.
	// It gets a copy: Write returns when the write is abandoned, and the caller
	// (fmt) then reuses p while the write is still blocked on it.
	buf := bytes.Clone(p)
	go func() {
		n, err := g.w.Write(buf)
		done <- writeResult{n, err}
	}()
	var r writeResult
	select {
	case r = <-done:
	case <-g.s.kill:
		select {
		case r = <-done:
		case <-time.After(killWriteWait):
			g.abandoned.Store(true)
			return len(p), nil
		}
	}
	if r.err != nil {
		g.s.gone.CompareAndSwap(nil, &g.name)
		g.s.requestStop()
	}
	return r.n, r.err
}
