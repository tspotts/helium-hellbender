//go:build !hhtest

package cli

import (
	"bytes"
	"testing"
)

// The shipped binary is built without the hhtest tag, so a stray
// HH_EXEC_TERMINAL_WIDTH must not make a pipe a terminal.
func TestTerminalWidthIgnoresTheEnvironmentInProductionBuild(t *testing.T) {
	t.Setenv("HH_EXEC_TERMINAL_WIDTH", "60")
	if got := terminalWidth(&bytes.Buffer{}); got != 0 {
		t.Fatalf("terminalWidth = %d, want 0: production build honours HH_EXEC_TERMINAL_WIDTH", got)
	}
}
