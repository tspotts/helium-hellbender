package cli

import (
	"os"
	"os/exec"
	"syscall"

	"github.com/tspotts/helium-hellbender/internal/config"
)

// backgroundSyncArgs is the child's argv. It carries the run's Overrides so
// the child fetches with the Settings that decided a Scope was Due.
func backgroundSyncArgs(cfgPath string, ov config.Overrides) []string {
	args := append([]string{"--config", cfgPath}, ov.Args()...)
	return append(args, "sync", "--background")
}

// executable is how spawnBackgroundSync finds the binary to run; tests point it
// at something else.
var executable = os.Executable

// spawnBackgroundSync starts a detached `hh sync --background`. It is
// best-effort and never waits: the caller answers from the current Cache.
func (a *app) spawnBackgroundSync() <-chan struct{} {
	exe, err := executable()
	if err != nil {
		return nil
	}
	cmd := exec.Command(exe, backgroundSyncArgs(a.cfgPath, a.overrides)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
	return nil
}
