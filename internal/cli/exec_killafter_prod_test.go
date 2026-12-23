//go:build !hhtest

package cli

import "testing"

// The shipped binary is built without the hhtest tag, so a stray
// HH_EXEC_KILL_AFTER must not change the grace delay.
func TestExecKillAfterIgnoresTheEnvironmentInProductionBuild(t *testing.T) {
	t.Setenv("HH_EXEC_KILL_AFTER", "1ms")
	if got := execKillAfter(); got != 0 {
		t.Fatalf("execKillAfter = %v, want 0: production build honours HH_EXEC_KILL_AFTER", got)
	}
}
