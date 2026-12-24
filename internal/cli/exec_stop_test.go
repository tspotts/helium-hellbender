package cli

import (
	"errors"
	"sync"
	"syscall"
	"testing"
	"time"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

// blockedWriter is a pipe whose reader is alive and not reading: Write never
// returns until release is closed.
// entered is closed by the first Write, so a test knows the write has begun.
type blockedWriter struct {
	release chan struct{}
	entered chan struct{}
	once    *sync.Once
}

func newBlockedWriter() blockedWriter {
	return blockedWriter{release: make(chan struct{}), entered: make(chan struct{}), once: new(sync.Once)}
}

func (b blockedWriter) Write(p []byte) (int, error) {
	b.once.Do(func() { close(b.entered) })
	<-b.release
	return len(p), nil
}

// A failed write to stderr stops the run as one to stdout does, and the stream
// that failed is the one named.
func TestAFailedWriteStopsTheRunAndNamesTheStream(t *testing.T) {
	for _, name := range []string{"stdout", "stderr"} {
		s := newExecStop()
		if _, err := s.guardOutput(failingWriter{}, name).Write([]byte("x")); err == nil {
			t.Errorf("%s: the write error was swallowed", name)
		}
		select {
		case <-s.stop:
		default:
			t.Errorf("%s: a failed write did not stop the run", name)
		}
		if got := s.closedStream(); got != name {
			t.Errorf("closedStream = %q, want %q", got, name)
		}
	}
}

// waitEntered waits for the Write of a test writer to have begun, so that the
// kill that follows meets a write that is blocked, and not one yet to start.
func waitEntered(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the write never began")
	}
}

// A reader that stays open and stops reading blocks a write for good. The kill
// (a second signal) gives up on it: the blocked write returns, what was meant
// for the stream is discarded, and later writes do not block.
func TestKillAbandonsABlockedWrite(t *testing.T) {
	w := newBlockedWriter()
	defer close(w.release)
	s := newExecStop()
	g := s.guardOutput(w, "stdout")
	returned := make(chan struct{})
	go func() { g.Write([]byte("x")); close(returned) }()
	waitEntered(t, w.entered)
	s.requestKill()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("a blocked write did not return after the kill")
	}
	later := make(chan struct{})
	go func() { g.Write([]byte("y")); close(later) }()
	select {
	case <-later:
	case <-time.After(2 * time.Second):
		t.Fatal("a write after the kill blocked")
	}
	if s.closedStream() != "" {
		t.Errorf("an abandoned write is not a closed stream, got %q", s.closedStream())
	}
}

// recordingWriter records what a Write was given when it is let go, which can
// be after the caller has reused its buffer.
type recordingWriter struct {
	release chan struct{}
	got     chan string
	entered chan struct{}
}

func (r recordingWriter) Write(p []byte) (int, error) {
	close(r.entered)
	<-r.release
	r.got <- string(p)
	return len(p), nil
}

// A write that is abandoned after the kill returns to a caller that then reuses
// its buffer (fmt does); the write that is still blocked must go on holding what
// it was given, not what the buffer holds by then.
func TestAnAbandonedWriteKeepsItsOwnBytes(t *testing.T) {
	r := recordingWriter{release: make(chan struct{}), got: make(chan string, 1), entered: make(chan struct{})}
	s := newExecStop()
	g := s.guardOutput(r, "stdout")
	buf := []byte("AAAA")
	returned := make(chan struct{})
	go func() { g.Write(buf); close(returned) }()
	waitEntered(t, r.entered)
	s.requestKill()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("the blocked write did not return after the kill")
	}
	copy(buf, "BBBB") // the caller reuses its buffer
	close(r.release)
	select {
	case got := <-r.got:
		if got != "AAAA" {
			t.Errorf("the abandoned write saw %q, want %q", got, "AAAA")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the abandoned write never finished")
	}
}

// A signal is the first one when no signal came before it, whatever else has
// stopped the run: a closed stdout (hh exec ... | head -1) has stopped it, and
// the first Ctrl-C after that is a request to stop, not the second signal that
// kills the children with no grace.
func TestTheFirstSignalAfterAClosedStreamDoesNotKill(t *testing.T) {
	s := newExecStop()
	release := s.watchSignals()
	defer release()
	s.guardOutput(failingWriter{}, "stdout").Write([]byte("x")) // stops the run
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !s.signaled.Load() {
		if time.Now().After(deadline) {
			t.Fatal("the signal was not seen")
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case <-s.kill:
		t.Fatal("the first signal killed the children")
	case <-time.After(200 * time.Millisecond):
	}
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.kill:
	case <-time.After(2 * time.Second):
		t.Fatal("the second signal did not kill")
	}
}
