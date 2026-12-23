package runner

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"sync"
	"testing"
)

// teeRecorder is an Options.Tee that keeps every byte each job wrote on each
// stream. Run calls Tee from a goroutine per job, so it locks; the buffers are
// each written by one copy, so they need no lock of their own.
type teeRecorder struct {
	jobs []Job // Tee is given a position; the label is the job's
	mu   sync.Mutex
	got  map[string]*bytes.Buffer // "label/stream" to the bytes
	seen []string                 // every "label/stream" Tee was asked about
}

func (r *teeRecorder) tee(job int, s Stream) io.Writer {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := r.jobs[job].Label + "/stdout"
	if s == Stderr {
		key = r.jobs[job].Label + "/stderr"
	}
	if r.got == nil {
		r.got = map[string]*bytes.Buffer{}
	}
	r.seen = append(r.seen, key)
	r.got[key] = &bytes.Buffer{}
	return r.got[key]
}

func (r *teeRecorder) bytes(key string) string {
	if b := r.got[key]; b != nil {
		return b.String()
	}
	return "<no writer>"
}

// Options.Tee gives a caller the raw bytes of each stream of each job: unlike
// OnLine, which cuts lines and drops whether the last one had a newline, so a
// caller cannot tell "a\n" from "a" by it. Each stream's bytes arrive in the
// order the job wrote them, whole, with the newlines the job wrote, and the
// two streams do not mix. It works with DiscardOutput, which is how a caller
// that keeps its own bounded copy runs.
func TestTeeGetsEveryByteOfEachStreamAsTheJobWroteIt(t *testing.T) {
	jobs := []Job{
		{Label: "ends-in-newline", Argv: []string{"sh", "-c", `printf 'a\nb\n'; printf 'e1\n' >&2`}},
		{Label: "no-final-newline", Argv: []string{"sh", "-c", `printf 'a\nb'; printf 'e1\ne2' >&2`}},
		{Label: "silent", Argv: []string{"true"}},
	}
	rec := teeRecorder{jobs: jobs}
	results := Run(jobs, Options{DiscardOutput: true, Tee: rec.tee})
	for _, r := range results {
		if r.Kind != Succeeded || len(r.Stdout) != 0 || len(r.Stderr) != 0 {
			t.Errorf("%s: %+v, want success with no output kept", r.Label, r)
		}
	}
	for key, want := range map[string]string{
		"ends-in-newline/stdout":  "a\nb\n",
		"ends-in-newline/stderr":  "e1\n",
		"no-final-newline/stdout": "a\nb",
		"no-final-newline/stderr": "e1\ne2",
		"silent/stdout":           "",
		"silent/stderr":           "",
	} {
		if got := rec.bytes(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// Tee is asked only about a job whose process starts: a job that was never
// built has no output to give. A Tee that returns nil for a stream takes none
// of it, and the job still runs.
func TestTeeIsAskedOnlyForJobsThatStartAndMayDeclineAStream(t *testing.T) {
	jobs := []Job{
		{Label: "never-built", Unreachable: errors.New("no address")},
		{Label: "built", Argv: []string{"sh", "-c", `echo out; echo err >&2`}},
	}
	rec := teeRecorder{jobs: jobs}
	results := Run(jobs, Options{Tee: func(job int, s Stream) io.Writer {
		if s == Stderr {
			return nil
		}
		return rec.tee(job, s)
	}})
	if results[0].Kind != Unreachable || results[1].Kind != Succeeded {
		t.Errorf("kinds %d and %d, want Unreachable and Succeeded", results[0].Kind, results[1].Kind)
	}
	if len(rec.seen) != 1 || rec.seen[0] != "built/stdout" {
		t.Errorf("Tee gave a writer for %q, want only built/stdout", rec.seen)
	}
	// Without DiscardOutput the Result still has everything, whatever Tee took.
	if got := string(results[1].Stdout); got != "out\n" {
		t.Errorf("Result.Stdout = %q, want %q", got, "out\n")
	}
}

// A caller that reads bytes through Tee and has no OnLine must not pay for
// lines it never asked for: a job that writes 30 MB without one newline must not
// make Run buffer a 30 MB line only to throw it away. TotalAlloc counts what was
// allocated, whatever the collector has freed, so the bound holds on a busy
// machine; it is far above what the copying itself allocates and far below one
// buffered line.
func TestRunWithoutOnLineBuffersNoLines(t *testing.T) {
	const written = 30_000_000
	var sunk int64
	before := totalAlloc()
	results := Run([]Job{{Label: "one-long-line", Argv: []string{"sh", "-c", "head -c 30000000 /dev/zero"}}}, Options{
		DiscardOutput: true,
		Tee: func(_ int, s Stream) io.Writer {
			if s == Stderr {
				return nil
			}
			return writerFunc(func(p []byte) { sunk += int64(len(p)) })
		},
	})
	if used := totalAlloc() - before; used > 10_000_000 {
		t.Errorf("Run allocated %d bytes for a %d-byte line it had no handler for", used, written)
	}
	if results[0].Kind != Succeeded || sunk != written {
		t.Errorf("kind %d, Tee got %d bytes, want success and %d", results[0].Kind, sunk, written)
	}
}

type writerFunc func([]byte)

func (f writerFunc) Write(p []byte) (int, error) { f(p); return len(p), nil }

func totalAlloc() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.TotalAlloc
}
