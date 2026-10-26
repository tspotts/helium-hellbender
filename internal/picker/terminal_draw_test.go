package picker

import (
	"bytes"
	"strings"
	"testing"
)

// A frame is one synchronized update, so the terminal renders it once rather
// than between the writes that make it up; a frame that changes nothing writes
// nothing, not even the markers.
func TestProgramDrawsEachFrameAsOneSynchronizedUpdate(t *testing.T) {
	var out bytes.Buffer
	p := &program{m: New(engine, "ab"), w: 40, h: 10, sink: &frameSink{fw: newFrameWriter(), out: &out}}
	p.draw()
	got := out.String()
	if !strings.HasPrefix(got, "\x1b[?2026h") || !strings.HasSuffix(got, "\x1b[?2026l") {
		t.Fatalf("first frame is not wrapped in synchronized-update markers: %q", got)
	}
	out.Reset()
	p.draw()
	if out.Len() != 0 {
		t.Fatalf("an unchanged frame wrote %q", out.String())
	}
}
