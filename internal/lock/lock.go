// Package lock provides the global advisory lock that serializes Syncs.
package lock

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Lock is a held advisory lock. It is released when the process exits, even
// on a crash, because it is an flock on an open file.
type Lock struct{ f *os.File }

// Release drops the lock.
func (l *Lock) Release() { l.f.Close() }

func open(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
}

// TryAcquire takes the lock without waiting. ok is false when another
// process holds it.
func TryAcquire(path string) (l *Lock, ok bool, err error) {
	f, err := open(path)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if err == syscall.EWOULDBLOCK {
			return nil, false, nil
		}
		return nil, false, err
	}
	return &Lock{f}, true, nil
}

// Held reports whether another process holds the lock. It takes the lock for
// an instant to find out, so it cannot be used while holding it yourself.
func Held(path string) bool {
	l, ok, err := TryAcquire(path)
	if err != nil {
		return false
	}
	if ok {
		l.Release()
	}
	return !ok
}

// Acquire takes the lock, waiting for the holder as long as ctx allows.
// onWait is called once if the lock is held; waited reports whether it was.
func Acquire(ctx context.Context, path string, onWait func()) (l *Lock, waited bool, err error) {
	for {
		l, ok, err := TryAcquire(path)
		if err != nil {
			return nil, waited, err
		}
		if ok {
			return l, waited, nil
		}
		if !waited {
			waited = true
			if onWait != nil {
				onWait()
			}
		}
		select {
		case <-ctx.Done():
			return nil, waited, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
