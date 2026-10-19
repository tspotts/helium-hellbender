package picker

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Run drives m on the terminal: it reads keys from in (a TTY), draws to out
// (a TTY) and returns when the user chooses a Host or cancels. It is a thin
// shell around Model; it is not covered by tests (no pty tests in v1).
func Run(m Model, in *os.File, out io.Writer) (Action, error) {
	restore, err := rawMode(in)
	if err != nil {
		return Action{}, err
	}
	defer restore()
	fmt.Fprint(out, "\x1b[?1049h") // alternate screen
	defer fmt.Fprint(out, "\x1b[?1049l")

	buf := make([]byte, 64)
	for {
		w, h := termSize(in)
		fmt.Fprint(out, "\x1b[H\x1b[2J", strings.ReplaceAll(m.View(w, h), "\n", "\r\n"))
		n, err := in.Read(buf)
		if err != nil {
			return Action{Kind: ActionCancel}, err
		}
		for _, k := range DecodeKeys(buf[:n]) {
			var act Action
			m, act = m.Update(k)
			if act.Kind != ActionNone {
				return act, nil
			}
		}
	}
}

func stty(in *os.File, args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = in
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}

func rawMode(in *os.File) (func(), error) {
	saved, err := stty(in, "-g")
	if err != nil {
		return nil, fmt.Errorf("stty: %w", err)
	}
	if _, err := stty(in, "raw", "-echo"); err != nil {
		return nil, fmt.Errorf("stty raw: %w", err)
	}
	return func() { stty(in, saved) }, nil
}

func termSize(in *os.File) (w, h int) {
	w, h = 80, 24
	if s, err := stty(in, "size"); err == nil {
		var rows, cols int
		if _, err := fmt.Sscanf(s, "%d %d", &rows, &cols); err == nil && rows > 0 && cols > 0 {
			w, h = cols, rows
		}
	}
	return w, h
}
