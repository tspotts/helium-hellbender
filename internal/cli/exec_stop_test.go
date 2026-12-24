package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/syncer"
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

// A signal that arrives after the run's own exit code was settled (while the
// summary or a dry run's lines are written) still makes the run interrupted.
func TestExitCodeIsInterruptedWheneverASignalCame(t *testing.T) {
	for _, c := range []struct {
		name             string
		signaled, closed bool
		code, want       int
	}{
		{"signal after a clean run", true, false, ExitOK, ExitInterrupted},
		{"signal after failed Hosts", true, false, ExitExecFailed, ExitInterrupted},
		{"signal and a closed stream", true, true, ExitError, ExitInterrupted},
		{"closed stream alone", false, true, ExitOK, ExitError},
		{"no signal, no closed stream", false, false, ExitExecFailed, ExitExecFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newExecStop()
			s.signaled.Store(c.signaled)
			if c.closed {
				name := "stdout"
				s.gone.Store(&name)
			}
			if got := s.exitCode(c.code); got != c.want {
				t.Errorf("exitCode(%d) = %d, want %d", c.code, got, c.want)
			}
		})
	}
}

// With an empty Cache the Exec syncs before it can resolve a Host, and that
// can take long. The signals are consumed by the Exec, so it has to end the
// wait itself: the first Ctrl-C ends hh with 130 although the sync goes on.
func TestASignalEndsTheInitialSyncOfAnExec(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	invPath := filepath.Join(root, "inv.ini")
	if err := os.WriteFile(invPath, []byte(execInv), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(root, "config.toml")
	if err := os.WriteFile(cfg, []byte("[settings]\nprobe_ssh_config = false\n"+
		"[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\""+invPath+"\"]\n"+invT()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HH_CONFIG", cfg)

	entered, release := make(chan struct{}), make(chan struct{})
	old := syncAll
	syncAll = func(*config.Config, *cache.Cache, []string, time.Time) ([]syncer.Report, error) {
		close(entered)
		<-release
		return nil, errors.New("released")
	}
	t.Cleanup(func() { syncAll = old; close(release) })

	done := make(chan int, 1)
	// The output goes nowhere: the sync goes on after the Exec has returned, and
	// may still write to it.
	go func() {
		done <- Run([]string{"exec", "example", "--", "true"}, io.Discard, io.Discard, buildinfo.Collect("test", "", "", nil))
	}()
	waitEntered(t, entered)
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != ExitInterrupted {
			t.Errorf("exit = %d, want %d", code, ExitInterrupted)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the Exec was still waiting for the sync 3s after Ctrl-C")
	}
}
