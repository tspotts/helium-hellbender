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
	ended bool // the job's process has ended
}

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
	if d.ended {
		_ = d.r.SetReadDeadline(time.Now().Add(waitDelay))
	}
}

// jobEnded is called once the job's process has ended. It closes the runner's
// copy of the pipe's write end, so the stream ends when nothing else holds it,
// and bounds how long a read waits for something that never comes.
func (d *drain) jobEnded() {
	d.mu.Lock()
	d.ended = true
	_ = d.r.SetReadDeadline(time.Now().Add(waitDelay))
	d.mu.Unlock()
	_ = d.w.Close()
}

// wait returns when the copy has ended, after jobEnded.
func (d *drain) wait() { <-d.done }
