//go:build !hhtest

package cli

// testTerminalWidth says nothing in the shipped binary: stdout is a terminal
// only when it is one.
func testTerminalWidth() (int, bool) { return 0, false }
