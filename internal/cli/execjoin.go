package cli

import (
	"crypto/sha256"
	"hash"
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

// retained is how many bytes of the stream the capture holds in memory.
func (c *capture) retained() int { return cap(c.head) }
