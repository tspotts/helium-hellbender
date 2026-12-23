package e2e

import (
	"slices"
	"testing"
)

// Group mode (-g, --group): a heading `==> <label> <==` on stdout whenever the
// Host a line belongs to is not the Host of the line written before it, then
// the line without a [label].

// Two Hosts that run one after another (-m 1), three lines each: a heading and
// three lines for the first, a heading and three lines for the second.
func TestExecGroupPrintsAHeadingThenEachHostsLines(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"-g", "--group"} {
		t.Run(flag, func(t *testing.T) {
			t.Parallel()
			e, bin, _ := execEnv(t, "")
			e.scriptSSH("web-01.example.internal", sshScript{stdout: "web-01 line 1\nweb-01 line 2\nweb-01 line 3\n"})
			e.scriptSSH("web-02.example.internal", sshScript{stdout: "web-02 line 1\nweb-02 line 2\nweb-02 line 3\n"})
			r := e.runSSH(bin, nil, "exec", "web", "!web-03", "--yes", flag, "-m", "1", "--", "journalctl", "-n", "3")
			want := "==> web-01.example.internal <==\n" +
				"web-01 line 1\nweb-01 line 2\nweb-01 line 3\n" +
				"==> web-02.example.internal <==\n" +
				"web-02 line 1\nweb-02 line 2\nweb-02 line 3\n"
			if r.code != 0 || r.stdout != want {
				t.Errorf("got %+v\nwant stdout:\n%s", r, want)
			}
			if want := "hh: 2 Hosts, 2 succeeded\n"; r.stderr != want {
				t.Errorf("stderr = %q, want %q", r.stderr, want)
			}
			if got := e.sshRuns(); !slices.Equal(got, []string{"web-01.example.internal", "web-02.example.internal"}) {
				t.Errorf("ssh ran for %q", got)
			}
		})
	}
}
