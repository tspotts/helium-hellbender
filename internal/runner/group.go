package runner

import (
	"os/exec"
	"syscall"
	"time"
)

// defaultKillAfter is how long a stopped job has to end before it is killed,
// when Options.KillAfter is zero.
const defaultKillAfter = 3 * time.Second

// runInOwnGroup runs cmd in a process group of its own and waits for it. A
// process in its own group does not get the terminal's Ctrl-C by itself, so the
// caller decides how it ends, and a signal sent to the group reaches everything
// the process started (an ssh's ProxyCommand, a script's sleep) and not just
// the process.
//
// When opts.Stop is closed while cmd runs, the group is sent SIGTERM, and
// stopped is true. A group that has not ended opts.KillAfter later, or when
// opts.Kill is closed, is sent SIGKILL.
func runInOwnGroup(cmd *exec.Cmd, opts Options) (stopped bool, err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	// Start has returned, so the process has exec'd and its group exists. The
	// group is named by the process's pid, and stays valid while any member runs.
	pgid := cmd.Process.Pid
	done := make(chan struct{})
	watched := make(chan bool)
	go func() {
		select {
		case <-done:
			watched <- false
			return
		case <-opts.Stop:
		}
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		grace := opts.KillAfter
		if grace <= 0 {
			grace = defaultKillAfter
		}
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			<-done
		case <-opts.Kill:
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			<-done
		}
		watched <- true
	}()
	err = cmd.Wait()
	close(done)
	return <-watched, err
}
