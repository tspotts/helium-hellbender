package cli

import (
	"bytes"
	"crypto/sha256"
	"runtime"
	"testing"
)

// patterned is n bytes in which no two chunks of a few KiB are alike, so a
// capture that kept (or compared) only a repeating part of the stream would be
// caught.
func patterned(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/251)
	}
	return b
}

// The Joined output groups Hosts on everything each wrote and prints only the
// start of it, so a capture keeps, for one stream of one Host, a digest and a
// byte count of all of it and a bounded copy of the start. A Host that prints
// 50 MB must leave hh holding about displayCap bytes of it, not 50 MB.
//
// This test is not parallel on purpose: it reads the allocator's running
// total, and Go runs a package's sequential tests before any parallel one, so
// nothing else allocates while it writes.
func TestCaptureOfFiftyMegabytesKeepsADigestACountAndTheFirstDisplayCapBytes(t *testing.T) {
	const total, chunk = 50 << 20, 64 << 10
	stream := patterned(chunk)
	var c capture
	want := sha256.New()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for written := 0; written < total; written += chunk {
		// The same bytes go to the capture and to the reference digest, which is
		// the independent source of truth for what the key must hold.
		if n, err := c.Write(stream); n != chunk || err != nil {
			t.Fatalf("Write = %d, %v, want %d, nil", n, err, chunk)
		}
		want.Write(stream)
	}
	runtime.ReadMemStats(&after)

	k := c.key()
	if k.n != total {
		t.Errorf("counted %d bytes, want %d", k.n, total)
	}
	if got := want.Sum(nil); !bytes.Equal(k.sum[:], got) {
		t.Errorf("digest %x, want %x", k.sum, got)
	}
	if !bytes.Equal(c.head, stream[:displayCap]) {
		t.Errorf("kept %d bytes, which are not the first %d of the stream", len(c.head), displayCap)
	}
	if got := c.retained(); got > displayCap {
		t.Errorf("holds %d bytes of a %d-byte stream, want at most %d", got, total, displayCap)
	}
	// Written 800 times 64 KiB; allocating anything near that would be keeping
	// it. What is left is slack for the 8 KiB head and the hash state.
	if used := after.TotalAlloc - before.TotalAlloc; used > 1<<20 {
		t.Errorf("writing %d bytes allocated %d", total, used)
	}
}

// Two Hosts whose output matches for the first displayCap bytes and differs
// after them print the same start, so only the digest and count can tell them
// apart; and the same bytes written in other-sized pieces are the same key,
// because ssh hands output over in whatever pieces it likes.
func TestCaptureKeysDifferWhereTheStartsAreEqualAndNotWhereOnlyThePiecesDiffer(t *testing.T) {
	base := patterned(2 * displayCap)
	differsLate := bytes.Clone(base)
	differsLate[displayCap+100]++
	shorter := base[:len(base)-1]

	feed := func(b []byte, piece int) *capture {
		c := &capture{}
		for len(b) > 0 {
			n := min(piece, len(b))
			c.Write(b[:n])
			b = b[n:]
		}
		return c
	}
	a, b := feed(base, 1000), feed(differsLate, 1000)
	if !bytes.Equal(a.head, b.head) {
		t.Fatal("the starts differ, so this test proves nothing about the digest")
	}
	if a.key() == b.key() {
		t.Error("two streams that differ after the first displayCap bytes have the same key")
	}
	if a.key() == feed(shorter, 1000).key() {
		t.Error("a stream and the same stream one byte shorter have the same key")
	}
	if a.key() != feed(base, 7).key() || a.key() != feed(base, len(base)).key() {
		t.Error("the same bytes written in different pieces have different keys")
	}
}

// A Host that wrote nothing on a stream (an unreachable Host never starts a
// process, so nothing calls Write at all) has the key of an empty stream, the
// same for every such Host.
func TestCaptureThatWasNeverWrittenToIsTheEmptyStream(t *testing.T) {
	var never, empty capture
	empty.Write(nil)
	if never.key() != empty.key() {
		t.Error("a capture nothing was written to and one that was written nothing differ")
	}
	k := never.key()
	if want := sha256.Sum256(nil); k.n != 0 || k.sum != want {
		t.Errorf("key = %x over %d bytes, want the digest of no bytes over 0", k.sum, k.n)
	}
	if len(never.head) != 0 || never.retained() != 0 {
		t.Errorf("kept %d bytes of nothing", never.retained())
	}
}
