//go:build hhtest

package cli

import (
	"os"
	"strconv"
)

// testTerminalWidth lets the end-to-end tests, whose stdout is never a
// terminal, run hh as if it were one: HH_EXEC_TERMINAL_WIDTH is a number of
// columns. It exists only in binaries built with -tags hhtest.
func testTerminalWidth() (int, bool) {
	n, err := strconv.Atoi(os.Getenv("HH_EXEC_TERMINAL_WIDTH"))
	return n, err == nil && n > 0
}
