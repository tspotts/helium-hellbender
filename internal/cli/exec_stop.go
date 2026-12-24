package cli

import (
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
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
	// signaled is set when a signal asked for the stop; outputGone when a write
	// to stdout failed. Both can be set: Ctrl-C in a pipeline ends the reader too.
	signaled   atomic.Bool
	outputGone atomic.Bool
}

func newExecStop() *execStop {
	return &execStop{stop: make(chan struct{}), kill: make(chan struct{})}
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
// called. A signal when the run is already stopping kills the children.
//
// It also handles SIGPIPE. Without a handler Go ends hh on a write to a closed
// stdout or stderr, and the children, each in a group of its own, would keep
// running. With one, such a write fails with an error instead.
func (s *execStop) watchSignals() (release func()) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	pipe := make(chan os.Signal, 1) // never read: the failed write is what stops the run
	signal.Notify(pipe, syscall.SIGPIPE)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-sigs:
				s.signaled.Store(true)
				if !s.requestStop() {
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
		close(done)
	}
}

// closedStream is the name of the stream whose write failed, or "".
func (s *execStop) closedStream() string { return "" }

// guardOutput returns w, except that a failed write to it stops the run.
func (s *execStop) guardOutput(w io.Writer, name string) io.Writer {
	return &stopOnWriteError{w: w, s: s}
}

type stopOnWriteError struct {
	w io.Writer
	s *execStop
}

// Unwrap is the writer that is guarded; isTerminal looks through it, so that
// guarding stdout does not make a terminal look like a pipe.
func (g *stopOnWriteError) Unwrap() io.Writer { return g.w }

func (g *stopOnWriteError) Write(p []byte) (int, error) {
	n, err := g.w.Write(p)
	if err != nil {
		g.s.outputGone.Store(true)
		g.s.requestStop()
	}
	return n, err
}
