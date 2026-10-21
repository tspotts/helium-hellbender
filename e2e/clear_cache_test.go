package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func (e *env) cacheFiles() []string {
	dir := filepath.Join(e.root, "xdg-cache", "hh")
	return []string{
		filepath.Join(dir, "cache.db"),
		filepath.Join(dir, "cache.db-wal"),
		filepath.Join(dir, "cache.db-shm"),
	}
}

func TestClearCacheRemovesCacheFilesAndLaterSyncRefillsIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	files := e.cacheFiles()
	if _, err := os.Stat(files[0]); err != nil {
		t.Fatalf("no cache.db after sync: %v", err)
	}
	// Leave sidecar files behind as a crashed process would.
	for _, f := range files[1:] {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	r := e.runC("clear-cache")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "Cache cleared")
	contains(t, r.stdout, "hh sync")
	for _, f := range files {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s still exists (err=%v)", filepath.Base(f), err)
		}
	}

	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	r = e.runC("search", "alpha")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "alpha")
}

func TestClearCacheSucceedsWhenNoCacheExists(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	r := e.runC("clear-cache")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "No Cache")
}

func TestClearCacheWorksWithoutConfig(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if r := e.runC("clear-cache"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestClearCacheRejectsArguments(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, args := range [][]string{{"clear-cache", "inv"}, {"clear-cache", "--bogus"}} {
		r := e.runC(args...)
		if r.code != 2 {
			t.Errorf("%v: exit %d, want 2 (%+v)", args, r.code, r)
		}
	}
}

func TestClearCacheWaitsForRunningSyncLock(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	e.runC("sync")
	release := e.holdLock()

	_, so, se, done := e.start("clear-cache")
	waitFor(t, "waiting message", func() bool { return se.String() != "" })
	contains(t, se.String(), "background sync in progress")
	if _, err := os.Stat(e.cacheFiles()[0]); err != nil {
		t.Fatalf("cache removed while the lock was held: %v", err)
	}

	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("exit: %v\n%s", err, se.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("clear-cache did not return after lock release")
	}
	contains(t, so.String(), "Cache cleared")
	if _, err := os.Stat(e.cacheFiles()[0]); !os.IsNotExist(err) {
		t.Errorf("cache.db still exists (err=%v)", err)
	}
}
