package lock

import (
	"path/filepath"
	"testing"
)

func TestHeldSeesAnotherHolderAndLeavesTheLockFree(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.lock")
	if Held(path) {
		t.Fatal("nobody holds the lock yet")
	}
	l, ok, err := TryAcquire(path)
	if err != nil || !ok {
		t.Fatalf("acquire: %v %v", ok, err)
	}
	if !Held(path) {
		t.Error("the lock is held")
	}
	l.Release()
	if Held(path) {
		t.Error("the lock was released")
	}
	// The probe takes the lock for an instant and must give it back.
	l, ok, err = TryAcquire(path)
	if err != nil || !ok {
		t.Fatalf("a probe left the lock held: %v %v", ok, err)
	}
	l.Release()
}
