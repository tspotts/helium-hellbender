package cli

import (
	"os"
	"testing"
)

// Guarding stdout must not make a terminal look like a pipe, or colour (which
// follows the terminal) would be off in every Exec. It needs a terminal, so it
// is skipped where there is none (CI); a developer's `just check` runs it.
func TestGuardedOutputIsStillATerminal(t *testing.T) {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no controlling terminal")
	}
	defer tty.Close()
	if !isTerminal(tty) {
		t.Fatal("isTerminal does not see /dev/tty as a terminal")
	}
	if guarded := newExecStop().guardOutput(tty); !isTerminal(guarded) {
		t.Error("isTerminal does not look through the guard on a terminal")
	}
}
