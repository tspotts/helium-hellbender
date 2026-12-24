package cli

import (
	"io"
	"os"

	"github.com/charmbracelet/x/term"
)

// defaultWidth is the width the Joined output lays itself out in when stdout is
// not a terminal (a pipe, a file), or is one whose size cannot be read.
const defaultWidth = 80

// terminalWidth is the number of columns of w when w is a terminal, and 0 when
// it is not (a pipe, a file, a test's buffer). Like newInk it must be given w
// before guardOutput wraps it: it looks at the file itself.
func terminalWidth(w io.Writer) int {
	if n, ok := testTerminalWidth(); ok {
		return n
	}
	f, ok := w.(*os.File)
	if !ok || !term.IsTerminal(f.Fd()) {
		return 0
	}
	if cols, _, err := term.GetSize(f.Fd()); err == nil && cols > 0 {
		return cols
	}
	return defaultWidth
}
