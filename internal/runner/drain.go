package runner

import (
	"io"
	"os"
	"sync"
	"time"
)

// drain copies one output stream of a job from a pipe the runner owns to a
// writer. exec.Cmd would do the same given a writer, but it ends the copy
// itself: once the process has ended, Wait gives the copy WaitDelay to finish
// and then closes the pipe, throwing away what was in it. That cannot tell a
// pipe a local process holds open with nothing to say (a ProxyCommand) from a
// reader that is slow to take what is there (a pager), and the second must lose
// nothing. A drain tells them apart by when it last had something to read.
//
// While the job runs there is no limit. The reader writes to the writer, which
// may block for as long as it likes: the pipe then fills, and the job's own
// write blocks, so what is held in memory stays bounded.
type drain struct {
	r    *os.File // read by the drain
	w    *os.File // the job's end, closed by jobEnded
	done chan struct{}

	mu    sync.Mutex
	ended bool      // the job's process has ended
	hard  time.Time // when set, the latest a read may wait, busy or not (hurry)
	keep  bool      // after hard, what is already in the pipe is still read (hurry)
	after int       // bytes read since hurry
}

// Once the time hurry gave has passed, a drain that keeps what is buffered
// reads on while there is something to read at once: tailIdle is how long it
// waits for the next byte, and maxBuffered how much it reads at the most. A
// pipe holds no more than the system's limit for one (1 MiB at the largest), so
// what a slow consumer has not taken yet fits; a process that goes on writing
// does not.
const (
	tailIdle    = 10 * time.Millisecond
	maxBuffered = 1 << 20
)

// newDrain makes a pipe and starts copying what is written to its write end
// (the job's stdout or stderr) to dst.
func newDrain(dst io.Writer) (*drain, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	d := &drain{r: r, w: w, done: make(chan struct{})}
	go d.copy(dst)
	return d, nil
}

func (d *drain) copy(dst io.Writer) {
	defer close(d.done)
	defer d.r.Close()
	buf := make([]byte, 32<<10)
	for {
		d.arm()
		n, err := d.r.Read(buf)
		if n > 0 {
			d.count(n)
			// An error here is dst giving up on the output; the job is still
			// emptied, so it never blocks on a pipe nobody reads.
			_, _ = dst.Write(buf[:n])
		}
		if err != nil {
			return // the end of the stream, or the pipe was idle for waitDelay
		}
	}
}

// arm bounds the next read once the job's process has ended: it waits for
// something to read for waitDelay, so only time spent with nothing to read
// counts, and not time spent writing what was read.
func (d *drain) arm() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ended || !d.hard.IsZero() {
		_ = d.r.SetReadDeadline(d.deadline())
	}
}

// count notes n bytes that a read has returned.
func (d *drain) count(n int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.hard.IsZero() {
		d.after += n
	}
}

// deadline is how long the next read may wait: waitDelay, or less when hurry
// has set a time that is sooner. When that time has passed, a read that keeps
// what is buffered waits tailIdle (until maxBuffered bytes are read) and any
// other does not wait at all.
func (d *drain) deadline() time.Time {
	now := time.Now()
	t := now.Add(waitDelay)
	if d.hard.IsZero() {
		return t
	}
	if now.Before(d.hard) {
		if d.hard.Before(t) {
			return d.hard
		}
		return t
	}
	if d.keep && d.after < maxBuffered {
		return now.Add(tailIdle)
	}
	return d.hard
}

// hurry ends the drain by until at the latest, even if the pipe stays busy:
// something that is not the job (a process that left its group) goes on
// writing to it, and a signal or the job's timeout must still end the run. What
// is already in the pipe is read until then.
//
// With keep, what is in the pipe when until has passed is read all the same, up
// to maxBuffered bytes: a consumer that is slow to take the output of a job that
// succeeded is no reason to throw it away. Without it (the second signal asks
// for no more waiting) the drain ends at until.
func (d *drain) hurry(until time.Time, keep bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	// The first ask decides, and an ask for no more waiting is never undone.
	d.keep = keep && (d.hard.IsZero() || d.keep)
	if d.hard.IsZero() || until.Before(d.hard) {
		d.hard = until
	}
	_ = d.r.SetReadDeadline(d.hard)
}

// jobEnded is called once the job's process has ended. It closes the runner's
// copy of the pipe's write end, so the stream ends when nothing else holds it,
// and bounds how long a read waits for something that never comes.
func (d *drain) jobEnded() {
	d.mu.Lock()
	d.ended = true
	_ = d.r.SetReadDeadline(d.deadline())
	d.mu.Unlock()
	_ = d.w.Close()
}

// wait returns when the copy has ended, after jobEnded.
func (d *drain) wait() { <-d.done }
