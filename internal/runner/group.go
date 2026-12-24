package runner

import (
	"context"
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
// There are two ways the group is ended early. When ctx is done (the job's
// timeout), the group is sent SIGKILL at once, and timedOut is true. When
// opts.Stop is closed, the group is sent SIGTERM, and stopped is true; a group
// that has not ended opts.KillAfter later, or when opts.Kill is closed, is sent
// SIGKILL. The group has ended when its last member has, not its leader: a
// member that ignores SIGTERM is waited for, and killed, after the leader exits.
//
// timedOut says what the supervisor did, so a process that exited on its own
// just before the deadline is not a timeout whatever the clock says afterwards.
func runInOwnGroup(ctx context.Context, cmd *exec.Cmd, opts Options) (stopped, timedOut bool, err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Run looked at Stop before it started this job, and setting up the job took
	// time: a stop that came in between must not start a process that would run
	// the Remote command after Ctrl-C.
	select {
	case <-opts.Stop:
		return true, false, nil
	default:
	}
	if err := cmd.Start(); err != nil {
		return false, false, err
	}
	// Start has returned, so the process has exec'd and its group exists. The
	// group is named by the process's pid, and stays valid while any member runs.
	pgid := cmd.Process.Pid
	done := make(chan struct{})
	type outcome struct{ stopped, timedOut bool }
	watched := make(chan outcome)
	go func() {
		select {
		case <-done:
			watched <- outcome{}
			return
		case <-ctx.Done():
			// The process may have ended in the same instant; then it is not a timeout.
			select {
			case <-done:
				watched <- outcome{}
				return
			default:
			}
			// The timeout: no grace, as there was none before the group.
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			<-done
			watched <- outcome{timedOut: true}
			return
		case <-opts.Stop:
			// select picks at random among what is ready: a process that ended in
			// the same instant is not signalled (its group may be gone, and its
			// pid someone else's) and is not Interrupted.
			select {
			case <-done:
				watched <- outcome{}
				return
			default:
			}
		}
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		grace := opts.KillAfter
		if grace <= 0 {
			grace = defaultKillAfter
		}
		timer := time.NewTimer(grace)
		defer timer.Stop()
		killed := false
		kill := func() {
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			killed = true
		}
		select {
		case <-done:
		case <-timer.C:
			kill()
			<-done
		case <-opts.Kill:
			kill()
			<-done
		}
		// The leader has ended; a member of its group may not have.
		for retries := 0; groupAlive(pgid); {
			if killed {
				// SIGKILL cannot be ignored; only the time init takes to reap is left.
				if retries++; retries > 100 {
					break
				}
			}
			select {
			case <-timer.C:
				kill()
			case <-opts.Kill:
				kill()
			case <-time.After(10 * time.Millisecond):
			}
		}
		watched <- outcome{stopped: true}
	}()
	err = cmd.Wait()
	close(done)
	o := <-watched
	return o.stopped, o.timedOut, err
}

// groupAlive reports whether any process of the group pgid is left.
func groupAlive(pgid int) bool {
	err := syscall.Kill(-pgid, 0)
	return err == nil || err == syscall.EPERM
}

// watchSurvivors goes on honouring Stop, Kill and the job's timeout after the
// job's process has ended, while drains still read what the group's other
// members (a ProxyCommand, a ControlPersist master, a script's background
// job) write. Without it a signal that comes then is not acted on, and a member
// that prints without pause keeps Run from ever returning. The returned
// function ends the watch.
//
// A stop sends the group SIGTERM, and SIGKILL after opts.KillAfter; Kill sends
// SIGKILL and gives the drains no more time; the timeout sends SIGKILL and gives
// them waitDelay. Something that left the group (setsid) is not reached by the
// signals, only by the drains' limit.
func watchSurvivors(ctx context.Context, pgid int, opts Options, drains []*drain) (end func()) {
	quit := make(chan struct{})
	go func() {
		stop, kill, expired := opts.Stop, opts.Kill, ctx.Done()
		var grace <-chan time.Time
		signal := func(sig syscall.Signal) {
			if groupAlive(pgid) {
				_ = syscall.Kill(-pgid, sig)
			}
		}
		for {
			select {
			case <-quit:
				return
			case <-expired:
				expired = nil
				signal(syscall.SIGKILL)
				for _, d := range drains {
					d.hurry(time.Now().Add(waitDelay))
				}
			case <-stop:
				stop = nil
				signal(syscall.SIGTERM)
				after := opts.KillAfter
				if after <= 0 {
					after = defaultKillAfter
				}
				grace = time.After(after)
			case <-grace:
				grace = nil
				signal(syscall.SIGKILL)
			case <-kill:
				kill = nil
				signal(syscall.SIGKILL)
				for _, d := range drains {
					d.hurry(time.Now())
				}
			}
		}
	}()
	return func() { close(quit) }
}
