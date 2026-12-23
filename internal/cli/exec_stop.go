package cli

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// execStop is how an Exec ends early. A signal (Ctrl-C, SIGTERM, SIGHUP) stops
// it, so that hh can print what finished and exit 130; a second signal while hh
// waits for the children ends the wait for them to exit and kills them.
type execStop struct {
	// stop is closed when the run should end; the runner stops its children.
	stop     chan struct{}
	stopOnce sync.Once
	// kill is closed when the children should be killed without more waiting.
	kill     chan struct{}
	killOnce sync.Once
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
func (s *execStop) watchSignals() (release func()) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-sigs:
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
		close(done)
	}
}
