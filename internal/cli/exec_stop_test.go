package cli

import (
	"errors"
	"testing"
	"time"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

// blockedWriter is a pipe whose reader is alive and not reading: Write never
// returns until release is closed.
type blockedWriter struct{ release chan struct{} }

func (b blockedWriter) Write(p []byte) (int, error) { <-b.release; return len(p), nil }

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

// A reader that stays open and stops reading blocks a write for good. The kill
// (a second signal) gives up on it: the blocked write returns, what was meant
// for the stream is discarded, and later writes do not block.
func TestKillAbandonsABlockedWrite(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	s := newExecStop()
	g := s.guardOutput(blockedWriter{release}, "stdout")
	returned := make(chan struct{})
	go func() { g.Write([]byte("x")); close(returned) }()
	time.Sleep(50 * time.Millisecond) // let the write block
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
}

func (r recordingWriter) Write(p []byte) (int, error) {
	<-r.release
	r.got <- string(p)
	return len(p), nil
}

// A write that is abandoned after the kill returns to a caller that then reuses
// its buffer (fmt does); the write that is still blocked must go on holding what
// it was given, not what the buffer holds by then.
func TestAnAbandonedWriteKeepsItsOwnBytes(t *testing.T) {
	r := recordingWriter{release: make(chan struct{}), got: make(chan string, 1)}
	s := newExecStop()
	g := s.guardOutput(r, "stdout")
	buf := []byte("AAAA")
	returned := make(chan struct{})
	go func() { g.Write(buf); close(returned) }()
	time.Sleep(50 * time.Millisecond) // let the write block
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
