package e2e

import "testing"

// The long flags that take a value accept it after an equals sign, as the
// Setting flags (--stale-after=1h) do; "--timeout=30s" must not be blamed on a
// Term.
func TestExecLongFlagsTakeTheirValueAfterAnEquals(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	spaced := e.runSSH(bin, nil, "exec", "web-01", "--max-jobs", "3", "--timeout", "30s", "--option", "ConnectTimeout=5", "--option", "Port=2222", "--addr", "external", "--dry-run", "--", "uname")
	want := "ssh -o BatchMode=yes -o ConnectTimeout=5 -o Port=2222 -- 192.0.2.11 uname\n"
	if spaced.code != 0 || spaced.stdout != want {
		t.Fatalf("with the values after a space: got %+v, want stdout %q", spaced, want)
	}
	equals := e.runSSH(bin, nil, "exec", "web-01", "--max-jobs=3", "--timeout=30s", "--option=ConnectTimeout=5", "--option=Port=2222", "--addr=external", "--dry-run", "--", "uname")
	if equals != spaced {
		t.Errorf("with the values after an equals sign: got %+v, want %+v", equals, spaced)
	}
}
