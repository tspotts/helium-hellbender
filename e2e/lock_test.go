package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// holdLock takes the global sync lock as another process would. The returned
// func releases it.
func (e *env) holdLock() (release func()) {
	e.t.Helper()
	dir := filepath.Join(e.root, "xdg-cache", "hh")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "sync.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		e.t.Fatal(err)
	}
	return func() { f.Close() }
}

// start launches hh without waiting for it.
func (e *env) start(args ...string) (*exec.Cmd, *syncBuffer, *syncBuffer, chan error) {
	e.t.Helper()
	cmd := exec.Command(binPath, append([]string{"--config", e.config}, args...)...)
	cmd.Env = []string{
		"HOME=" + e.root,
		"PATH=" + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(e.root, "xdg-config"),
		"XDG_CACHE_HOME=" + filepath.Join(e.root, "xdg-cache"),
		"XDG_STATE_HOME=" + filepath.Join(e.root, "xdg-state"),
	}
	so, se := &syncBuffer{}, &syncBuffer{}
	cmd.Stdout, cmd.Stderr = so, se
	if err := cmd.Start(); err != nil {
		e.t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return cmd, so, se, done
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestForegroundSyncWaitsForLockThenReturns(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	release := e.holdLock()

	_, so, se, done := e.start("sync")
	waitFor(t, "waiting message", func() bool { return se.String() != "" })
	contains(t, se.String(), "background sync in progress")

	select {
	case err := <-done:
		t.Fatalf("sync returned while lock held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("sync exit: %v\n%s", err, se.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sync did not return after lock release")
	}
	_ = so
}

func TestFirstRunSearchWaitsForRunningSyncThenSyncsIfStillEmpty(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	release := e.holdLock()

	_, so, se, done := e.start("search", "alpha")
	waitFor(t, "waiting message", func() bool { return se.String() != "" })
	contains(t, se.String(), "background sync in progress")
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("exit: %v\n%s", err, se.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("search did not finish")
	}
	contains(t, so.String(), "alpha")
}

func TestBackgroundSyncExitsSilentlyWhenLockHeld(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	release := e.holdLock()
	defer release()

	_, so, se, done := e.start("sync", "--background")
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("exit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("background sync did not exit while lock held")
	}
	if so.String() != "" || se.String() != "" {
		t.Errorf("not silent: %q %q", so.String(), se.String())
	}
}

func TestCtrlCWhileWaitingForLockExitsCleanly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	release := e.holdLock()
	defer release()

	cmd, _, se, done := e.start("sync")
	waitFor(t, "waiting message", func() bool { return se.String() != "" })
	cmd.Process.Signal(syscall.SIGINT)
	select {
	case err := <-done:
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 130 {
			t.Fatalf("exit = %v, want 130", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("did not exit on SIGINT")
	}
	notContains(t, se.String(), "goroutine")
}
