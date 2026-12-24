package e2e

import (
	"slices"
	"strings"
	"testing"
)

// -t (--trim) shows each Host as the shortest dot-separated prefix of its name
// that no other Host in the run shares, wherever a label is shown: in front of
// each line, group headings, Joined output and the summary. The
// Host's real name is never changed, so ssh is still run for the whole name.
// -a (--anonymous) hides the label in line mode.

// trimInv is two Hosts in different zones, so that their names differ only in
// the first and the second label.
const trimInv = `web-01.us-central1-a.example.internal
web-02.us-central1-b.example.internal
`

// trimEnv is an env with the Hosts of inv synced and a fake ssh first on PATH.
func trimEnv(t *testing.T, inv string) (e *env, binDir string) {
	t.Helper()
	e = newEnv(t)
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" +
		e.writeFile("inv.ini", inv) + "\"]\n" + invT())
	binDir, _ = e.fakeSSH()
	e.perTargetSSH()
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e, binDir
}

const (
	zoneA = "web-01.us-central1-a.example.internal"
	zoneB = "web-02.us-central1-b.example.internal"
)

// In line mode the label in front of each line is the trimmed one, on both
// streams. ssh is still
// run for each Host's whole name.
func TestExecTrimShortensTheLabelOfEachLine(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"-t", "--trim"} {
		t.Run(flag, func(t *testing.T) {
			t.Parallel()
			e, bin := trimEnv(t, trimInv)
			e.scriptSSH(zoneA, sshScript{stdout: "kernel a\n"})
			e.scriptSSH(zoneB, sshScript{stdout: "kernel b\n", stderr: "warning b\n"})
			r := e.runSSH(bin, nil, "exec", "web", flag, "-m", "1", "--", "uname", "-r")
			if r.code != 0 || r.stdout != "[web-01] kernel a\n[web-02] kernel b\n" {
				t.Errorf("got %+v\nwant stdout [web-01] kernel a, [web-02] kernel b", r)
			}
			if want := "[web-02] warning b\nhh: 2 Hosts, 2 succeeded\n"; r.stderr != want {
				t.Errorf("stderr = %q, want %q", r.stderr, want)
			}
			if got := e.sshRuns(); !slices.Equal(got, []string{zoneA, zoneB}) {
				t.Errorf("ssh ran for %q, want the whole names", got)
			}
			if got := e.sshArgv(zoneA); !slices.Contains(got, zoneA) || slices.Contains(got, "web-01") {
				t.Errorf("ssh got argv %q, want the whole name as the target", got)
			}
		})
	}
}

// Group headings show the trimmed label.
func TestExecTrimShortensTheGroupHeading(t *testing.T) {
	t.Parallel()
	e, bin := trimEnv(t, trimInv)
	e.scriptSSH(zoneA, sshScript{stdout: "kernel a\n"})
	e.scriptSSH(zoneB, sshScript{stdout: "kernel b\n"})
	r := e.runSSH(bin, nil, "exec", "web", "-t", "-g", "-m", "1", "--", "uname", "-r")
	want := "==> web-01 <==\nkernel a\n==> web-02 <==\nkernel b\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout:\n%s", r, want)
	}
}

// A Joined output lists Hosts by their trimmed labels, and grouping still goes
// by what the Hosts printed (two Hosts that print the same are one group).
func TestExecTrimShortensTheHostsOfAJoinedOutput(t *testing.T) {
	t.Parallel()
	e, bin := trimEnv(t, trimInv+"web-03.us-central1-c.example.internal\n")
	e.scriptSSH(zoneA, sshScript{stdout: "same\n"})
	e.scriptSSH(zoneB, sshScript{stdout: "same\n"})
	e.scriptSSH("web-03.us-central1-c.example.internal", sshScript{stdout: "other\n"})
	r := e.runSSH(bin, nil, "exec", "web", "-t", "-j", "--", "uname", "-r")
	want := "3 Hosts, 2 distinct Results\n" +
		"\n" +
		indexRow("2", 7, "exit 0", 6, "same") +
		indexRow("1", 3, "exit 0", 6, "other") +
		"\n" +
		"web-01\n" +
		"web-02\n" +
		"(2 of 3), exit 0\n" +
		"  same\n" +
		"\n" +
		"web-03 (1 of 3), exit 0\n" +
		"  other\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout:\n%s", r, want)
	}
}

// The summary names a Host that did not succeed by its trimmed label.
func TestExecTrimShortensTheNamesInTheSummary(t *testing.T) {
	t.Parallel()
	e, bin := trimEnv(t, trimInv)
	e.scriptSSH(zoneA, sshScript{stdout: "fine\n"})
	e.scriptSSH(zoneB, sshScript{stdout: "bad\n", exit: 3})
	r := e.runSSH(bin, nil, "exec", "web", "-t", "-m", "1", "--", "deploy")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	if want := "hh: 2 Hosts, 1 succeeded\nweb-02: exited 3\n"; r.stderr != want {
		t.Errorf("stderr = %q, want %q", r.stderr, want)
	}
}

// --dry-run names a Host that cannot be resolved by its trimmed label, too.
func TestExecTrimShortensAnUnreachableHostInADryRun(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "web", "-t", "--addr", "external", "--dry-run", "--", "id")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	// The reason Resolve gives names the Host in full; only the label is trimmed.
	contains(t, r.stderr, "web-03: unreachable: host web-03.example.internal has no external address")
}

// Hosts that share a first label are told apart by the second.
func TestExecTrimAddsLabelsWhereTheFirstDoNotSeparate(t *testing.T) {
	t.Parallel()
	e, bin := trimEnv(t, "web-01.example.internal\nweb-01.other.internal\ndb-01.example.internal\n")
	for _, h := range []string{"web-01.example.internal", "web-01.other.internal", "db-01.example.internal"} {
		e.scriptSSH(h, sshScript{stdout: "hi\n"})
	}
	r := e.runSSH(bin, nil, "exec", "01", "-t", "-m", "1", "--", "true")
	got := lines(r.stdout)
	slices.Sort(got)
	want := []string{"[db-01] hi", "[web-01.example] hi", "[web-01.other] hi"}
	if r.code != 0 || !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant lines %q", r, want)
	}
}

// The label has to be unique among the Hosts of this run, not of the Cache:
// the Query narrows the run to one Host, which is shown as its first label.
func TestExecTrimIsUniqueAmongTheHostsOfTheRun(t *testing.T) {
	t.Parallel()
	e, bin := trimEnv(t, "web-01.example.internal\nweb-01.other.internal\n")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "hi\n"})
	r := e.runSSH(bin, nil, "exec", "web-01.example", "-t", "--", "true")
	if r.code != 0 || r.stdout != "[web-01] hi\n" {
		t.Errorf("got %+v", r)
	}
}

// An IP address is never cut at its first dot, which would show 192.0.2.5 and
// 192.0.2.6 both as 192. It stays whole beside Hosts that are trimmed.
func TestExecTrimLeavesAnIPAddressWhole(t *testing.T) {
	t.Parallel()
	e, bin := trimEnv(t, "192.0.2.5\n192.0.2.6\nweb-01.example.internal\n")
	e.scriptSSH("192.0.2.5", sshScript{stdout: "five\n"})
	e.scriptSSH("192.0.2.6", sshScript{stdout: "six\n"})
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "web\n"})
	r := e.runSSH(bin, nil, "exec", "192", "-t", "-m", "1", "--", "true")
	got := lines(r.stdout)
	slices.Sort(got)
	want := []string{"[192.0.2.5] five", "[192.0.2.6] six"}
	if r.code != 0 || !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant lines %q", r, want)
	}
	r = e.runSSH(bin, nil, "exec", "!zzz", "-t", "-m", "1", "--", "true")
	got = lines(r.stdout)
	slices.Sort(got)
	want = []string{"[192.0.2.5] five", "[192.0.2.6] six", "[web-01] web"}
	if r.code != 0 || !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant lines %q", r, want)
	}
	if strings.Contains(r.stdout, "[192]") {
		t.Errorf("an address was cut at its first dot:\n%s", r.stdout)
	}
}

// The exec page names both flags, in both their forms. (The completion
// scripts offer the long forms and are checked in completion_test.go.)
func TestHelpListsExecTrimAndAnonymous(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("exec", "--help")
	contains(t, r.stdout, "-t, --trim")
	contains(t, r.stdout, "-a, --anonymous")
}
