package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/tspotts/helium-hellbender/internal/runner"
)

// displayCap is the most bytes of one stream of one Host that the Joined output
// keeps to print. It is a limit on the display only: Hosts are grouped on a
// digest of everything they wrote (ADR 0020), so it never changes a group.
const displayCap = 8 << 10

// streamKey is what makes two streams equal for the Joined output: a SHA-256
// digest and the byte count of everything written.
type streamKey struct {
	sum [sha256.Size]byte
	n   int64
}

// capture is what the Joined output keeps of one stream of one Host: the key
// of all of it, and a copy of only the first displayCap bytes, so a Host that
// prints 50 MB does not make hh hold 50 MB. It is an io.Writer for the runner's
// Options.Tee; the zero value is an empty stream.
type capture struct {
	sum  hash.Hash // nil until the first write
	n    int64
	head []byte // the first displayCap bytes; allocated at the first write
}

func (c *capture) Write(p []byte) (int, error) {
	if c.sum == nil {
		c.sum = sha256.New()
		c.head = make([]byte, 0, displayCap)
	}
	c.sum.Write(p)
	c.n += int64(len(p))
	if room := displayCap - len(c.head); room > 0 {
		c.head = append(c.head, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// key is the digest and the count of everything written so far.
func (c *capture) key() streamKey {
	k := streamKey{n: c.n}
	if c.sum == nil {
		k.sum = sha256.Sum256(nil)
		return k
	}
	c.sum.Sum(k.sum[:0])
	return k
}

// display is the part of the stream to print and how many bytes of it are left
// out. A stream of displayCap bytes or fewer is shown whole. A longer one is
// cut at the last line boundary within the first displayCap bytes (at
// displayCap itself when there is none: a single line longer than that).
func (c *capture) display() (shown []byte, omitted int64) {
	if c.n <= displayCap {
		return c.head, 0
	}
	shown = c.head
	if i := bytes.LastIndexByte(shown, '\n'); i >= 0 {
		shown = shown[:i+1]
	}
	return shown, c.n - int64(len(shown))
}

// retained is how many bytes of the stream the capture holds in memory.
func (c *capture) retained() int { return cap(c.head) }

// joinPresenter is Joined output: it keeps a capture of each stream of each
// Host while they run, and when all have ended prints one report that groups
// the Hosts by identical Results.
type joinPresenter struct {
	out    io.Writer
	ink    ink        // paints the report, which is all on out
	layout joinLayout // how wide it is and what it shows
	mu     sync.Mutex
	caps   map[int]*[2]capture // by the Host's position in the Host list: its stdout and its stderr
}

func newJoinPresenter(out io.Writer, k ink, l joinLayout) *joinPresenter {
	return &joinPresenter{out: out, ink: k, layout: l, caps: map[int]*[2]capture{}}
}

// attach asks the runner for each stream's bytes, and for no lines.
func (j *joinPresenter) attach(o *runner.Options) { o.Tee = j.tee }

// tee is the runner's Options.Tee. The runner calls it from a goroutine per
// Host; the capture it returns is written by one goroutine only. Hosts are told
// apart by position, not by label: two Hosts can have one name.
//
// The runner calls it for the stdout and then the stderr of every Attempt, so
// the stdout call starts the Host's captures afresh: the Joined output keeps only
// the last Attempt's output (ADR 0020).
func (j *joinPresenter) tee(job int, s runner.Stream) io.Writer {
	j.mu.Lock()
	defer j.mu.Unlock()
	if s == runner.Stdout || j.caps[job] == nil {
		j.caps[job] = new([2]capture)
	}
	return &j.caps[job][s]
}

// joinKey is what makes two Results the same.
type joinKey struct {
	kind           runner.Kind // so an unreachable or timed-out Host never joins one that ran
	status         int
	reason         string // the signal that ended a process, why a Host was unreachable
	stdout, stderr streamKey
}

// joinGroup is the Hosts that share one Result, and that Result.
type joinGroup struct {
	labels         []string
	result         runner.Result // the first Host's
	stdout, stderr *capture      // the first Host's
}

// finish prints the report: the count, an index with a row for each group, and
// the groups, the largest first and groups of a size in the order of their
// first Host in the Host list (which is the order of results). The biggest
// group is the usual case and the others are the ones to look at, so they end
// up next to the prompt.
func (j *joinPresenter) finish(results []runner.Result) {
	var groups []*joinGroup
	index := map[joinKey]*joinGroup{}
	j.mu.Lock() // the Hosts have ended, so nothing else writes; this is for the map
	defer j.mu.Unlock()
	var skipped []string
	for i, r := range results {
		if r.Kind == runner.Skipped { // never started, so it has no Result to group
			skipped = append(skipped, r.Label)
			continue
		}
		c := j.caps[i]
		if c == nil { // a Host that never started a process printed nothing
			c = new([2]capture)
		}
		k := joinKey{kind: r.Kind, status: r.Status, reason: r.Reason, stdout: c[runner.Stdout].key(), stderr: c[runner.Stderr].key()}
		g := index[k]
		if g == nil {
			g = &joinGroup{result: r, stdout: &c[runner.Stdout], stderr: &c[runner.Stderr]}
			index[k] = g
			groups = append(groups, g)
		}
		g.labels = append(g.labels, r.Label)
	}

	slices.SortStableFunc(groups, func(a, b *joinGroup) int { return len(b.labels) - len(a.labels) })

	k := j.ink
	count := func(n int) string { return k.paint(magenta, strconv.Itoa(n)) }
	var b strings.Builder
	ran := len(results) - len(skipped)
	fmt.Fprintf(&b, "%s %s, %s distinct %s\n", count(ran), plural(ran, "Host"), count(len(groups)), plural(len(groups), "Result"))
	b.WriteByte('\n')
	j.writeIndex(&b, groups, ran)
	for _, g := range groups {
		b.WriteByte('\n')
		j.writeHeader(&b, g, ran)
		if !j.writeDiff(&b, g, groups[0]) {
			writeStream(&b, g.stdout, k, runner.Stdout)
		}
		if g.stderr.n > 0 {
			b.WriteString("  " + k.paint(red, "stderr:") + "\n")
			writeStream(&b, g.stderr, k, runner.Stderr)
		}
	}
	if len(skipped) > 0 {
		b.WriteByte('\n')
		fmt.Fprintf(&b, "%s %s\n", k.paint(magenta, "skipped (--fail-fast, not started):"), strings.Join(skipped, " "))
	}
	io.WriteString(j.out, b.String())
}

// joinStatus is how a group's Result reads in the report. An unreachable
// Host's reason is not repeated: it names a Host (no Address) or says what
// every such Host's summary line already does.
func joinStatus(r runner.Result) string {
	switch {
	case r.Kind == runner.Succeeded:
		return "exit 0"
	case r.Kind == runner.Exited && r.Status >= 0:
		return fmt.Sprintf("exit %d", r.Status)
	case r.Kind == runner.Unreachable:
		return "unreachable"
	}
	return failureReason(r)
}

// writeStream writes what is printed of a stream, then a marker with the number
// of bytes left out if it was cut, or one that it ended without a newline (a
// stream that ends with one is a different Result from one that does not, so
// the two would otherwise read alike).
func writeStream(b *strings.Builder, c *capture, k ink, s runner.Stream) {
	shown, omitted := c.display()
	writeIndented(b, shown, k, s)
	// The markers are hh's notes on the output, not output, so they have the
	// colour of a count.
	switch {
	case omitted == 1:
		b.WriteString("  " + k.paint(magenta, "... [truncated, 1 more byte]") + "\n")
	case omitted > 1:
		fmt.Fprintf(b, "  %s\n", k.paint(magenta, fmt.Sprintf("... [truncated, %d more bytes]", omitted)))
	case len(shown) > 0 && shown[len(shown)-1] != '\n':
		b.WriteString("  " + k.paint(magenta, "\\ No newline at end of output") + "\n")
	}
}

// writeIndented writes text, which is output a Host printed, one line to a
// line, each indented two spaces so a group's output sits under its heading.
// The text of a line is painted as a line of stream s is, the indent is not.
func writeIndented(b *strings.Builder, text []byte, k ink, s runner.Stream) {
	if len(text) == 0 {
		return
	}
	// Only the stream's last newline ends its last line; a stream that is one
	// newline is one blank line.
	text = bytes.TrimSuffix(text, []byte("\n"))
	for _, l := range bytes.Split(text, []byte("\n")) {
		if len(l) > 0 {
			b.WriteString("  ")
		}
		b.WriteString(k.stream(s, string(l)))
		b.WriteByte('\n')
	}
}
