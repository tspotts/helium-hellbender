package runner

import (
	"os/exec"
	"syscall"
)

// runInOwnGroup runs cmd in a process group of its own and waits for it. A
// process in its own group does not get the terminal's Ctrl-C by itself, so the
// caller decides how it ends, and a signal sent to the group reaches everything
// the process started (an ssh's ProxyCommand, a script's sleep) and not just
// the process.
//
// When stop is closed while cmd runs, the group is sent SIGTERM, and stopped is
// true. A nil stop never closes.
func runInOwnGroup(cmd *exec.Cmd, stop <-chan struct{}) (stopped bool, err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	// Start has returned, so the process has exec'd and its group exists.
	done := make(chan struct{})
	watched := make(chan bool)
	go func() {
		select {
		case <-done:
			watched <- false
		case <-stop:
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
			<-done
			watched <- true
		}
	}()
	err = cmd.Wait()
	close(done)
	return <-watched, err
}
