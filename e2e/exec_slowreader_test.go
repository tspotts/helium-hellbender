package e2e

import (
	"bytes"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// runSSHSlowReader is runSSH, except that nothing reads hh's stdout for stall.
// A pipe holds only so much, so for that long hh's writes to stdout block, as
// they do when it feeds a pager or a paused terminal.
func (e *env) runSSHSlowReader(binDir string, stall time.Duration, args ...string) result {
	e.t.Helper()
	cmd := e.sshCmd(binDir, nil, args...)
	var se bytes.Buffer
	cmd.Stderr = &se
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		e.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		e.t.Fatal(err)
	}
	time.Sleep(stall)
	out, err := io.ReadAll(stdout)
	if err != nil {
		e.t.Fatal(err)
	}
	err = cmd.Wait()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	return result{string(out), se.String(), code}
}

// Spec story 17: nothing is silently truncated. A reader that is slow for
// longer than the few seconds a finished ssh's output pipe is given (a pager)
// must not cost any Host its output. Two Hosts print 300 KB each, which fills
// the pipe to hh's stdout and stops hh writing; a third prints 40 KB and ends
// while its lines are still waiting. When the reader wakes up, every line of
// every Host is there, and the Host that ended has succeeded.
func TestExecLineModeLosesNothingWhenStdoutIsReadSlowly(t *testing.T) {
	t.Parallel()
	const stall = 5 * time.Second // more than the delay a finished ssh's pipe is given
	e, bin, targets := fleetEnv(t, 3)
	var want []string
	for i, target := range targets {
		n, width := 1500, 200
		if i == 2 {
			n, width = 400, 100
		}
		lines := bigLines(n, width, byte('a'+i))
		e.scriptSSH(target, sshScript{stdout: strings.Join(lines, "\n") + "\n"})
		for _, l := range lines {
			want = append(want, "["+target+"] "+l)
		}
	}
	r := e.runSSHSlowReader(bin, stall, "exec", "web", "--yes", "--", "cat", "big")
	got := map[string]bool{}
	for _, l := range hostLines(r.stdout) {
		got[l] = true
	}
	missing := 0
	for _, l := range want {
		if !got[l] {
			missing++
		}
	}
	if missing > 0 {
		t.Errorf("%d of %d lines never arrived", missing, len(want))
	}
	if r.code != 0 || r.stderr != "hh: 3 Hosts, 3 succeeded\n" {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
}
