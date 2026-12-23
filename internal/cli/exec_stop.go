package cli

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// execStop is how an Exec ends early. A signal (Ctrl-C, SIGTERM, SIGHUP) stops
// it, so that hh can print what finished and exit 130.
type execStop struct {
	// stop is closed when the run should end; the runner stops its children.
	stop     chan struct{}
	stopOnce sync.Once
}

func newExecStop() *execStop {
	return &execStop{stop: make(chan struct{})}
}

func (s *execStop) requestStop() {
	s.stopOnce.Do(func() { close(s.stop) })
}

// watchSignals stops the run on SIGINT, SIGTERM or SIGHUP until release is
// called.
func (s *execStop) watchSignals() (release func()) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-sigs:
				s.requestStop()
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
