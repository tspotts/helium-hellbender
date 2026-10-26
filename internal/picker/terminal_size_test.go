package picker

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Without a renderer bubbletea does not know the terminal's size and starts the
// program with a 0x0 WindowSizeMsg; the program must keep the size Run read
// from the tty rather than draw into nothing.
func TestProgramIgnoresAnEmptyWindowSize(t *testing.T) {
	p := &program{m: New(engine, ""), w: 160, h: 40}
	p.Update(tea.WindowSizeMsg{})
	if p.w != 160 || p.h != 40 {
		t.Fatalf("size after a 0x0 WindowSizeMsg = %dx%d, want 160x40", p.w, p.h)
	}
	p.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if p.w != 100 || p.h != 30 {
		t.Fatalf("size after a 100x30 WindowSizeMsg = %dx%d, want 100x30", p.w, p.h)
	}
}
