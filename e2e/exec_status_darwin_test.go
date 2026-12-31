//go:build darwin

package e2e

import (
	"strings"
	"syscall"
	"testing"
)

// SIGINFO, which Ctrl-T sends in a terminal, gives the same report on macOS.
func TestExecStatusReportOnSIGINFO(t *testing.T) {
	t.Parallel()
	e, bin, _ := fleetEnv(t, 1)
	e.scriptSSH(web1, sshScript{delay: "3"})
	run := e.startHH(t, bin, nil, "exec", "web", "-j", "--", "uptime")
	e.waitForRuns(t, web1)
	if err := run.cmd.Process.Signal(syscall.SIGINFO); err != nil {
		t.Fatal(err)
	}
	interruptWaitFor(t, "the status report", func() bool { return strings.Contains(run.stderr.String(), "status:") })
	if r := run.wait(); r.code != 0 {
		t.Errorf("exit = %d, want 0", r.code)
	}
}
