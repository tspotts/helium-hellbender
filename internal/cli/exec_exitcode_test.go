package cli

import "testing"

// An Exec that has run exits 130 when Ctrl-C interrupted a Host, whatever else
// happened; 1 when stdout closed and nothing was interrupted; and otherwise the
// code the Results give. Ctrl-C comes first because in a pipeline it ends the
// reader of stdout too: the closed stdout is then the consequence, not the cause
// (ADR 0020). e2e/exec_interrupt_test.go runs the two together through the
// binary.
func TestExecExitCodePrecedence(t *testing.T) {
	for _, c := range []struct {
		name                    string
		interrupted, outputGone bool
		results                 int
		want                    int
	}{
		{"every Host succeeded", false, false, ExitOK, ExitOK},
		{"a Host did not succeed", false, false, ExitExecFailed, ExitExecFailed},
		{"stdout closed on its own", false, true, ExitOK, ExitError},
		{"stdout closed beats a failed Host", false, true, ExitExecFailed, ExitError},
		{"Ctrl-C", true, false, ExitExecFailed, ExitInterrupted},
		{"Ctrl-C beats a closed stdout", true, true, ExitExecFailed, ExitInterrupted},
		{"Ctrl-C beats a closed stdout, whatever the Results", true, true, ExitOK, ExitInterrupted},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := execExitCode(c.interrupted, c.outputGone, c.results); got != c.want {
				t.Errorf("execExitCode(%v, %v, %d) = %d, want %d", c.interrupted, c.outputGone, c.results, got, c.want)
			}
		})
	}
}
