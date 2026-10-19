package cli

import (
	"os"
	"os/exec"
	"syscall"
)

// spawnBackgroundSync starts a detached `sshf sync --background`. It is
// best-effort and never waits: the caller answers from the current Cache.
func (a *app) spawnBackgroundSync() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "--config", a.cfgPath, "sync", "--background")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}
