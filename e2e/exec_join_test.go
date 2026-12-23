package e2e

import (
	"testing"
)

// Joined output (-j, --join): hh waits for every Host, then prints one report
// on stdout that groups Hosts by identical Results. A group is its Hosts on one
// line, how many of the run they are, the Result, and then what they printed,
// indented two spaces. hh's own lines (the summary) stay on stderr.

const (
	kernelNew = "6.8.0-1014-gcp"
	kernelOld = "6.8.0-1009-gcp"
)

// Five Hosts, four print one line and one another: two groups, each Host named
// once, in the order of each group's first Host in the Host list.
func TestExecJoinGroupsHostsThatPrintTheSame(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"-j", "--join"} {
		t.Run(flag, func(t *testing.T) {
			t.Parallel()
			e, bin, targets := fleetEnv(t, 5)
			for i, target := range targets {
				kernel := kernelNew
				if i == 4 {
					kernel = kernelOld
				}
				e.scriptSSH(target, sshScript{stdout: kernel + "\n"})
			}
			r := e.runSSH(bin, nil, "exec", "web", "--yes", flag, "--", "uname", "-r")
			want := "5 Hosts, 2 distinct Results\n" +
				"\n" +
				"web-01.example.internal web-02.example.internal web-03.example.internal web-04.example.internal (4 of 5), exit 0\n" +
				"  " + kernelNew + "\n" +
				"\n" +
				"web-05.example.internal (1 of 5), exit 0\n" +
				"  " + kernelOld + "\n"
			if r.code != 0 || r.stdout != want {
				t.Errorf("got %+v\nwant stdout:\n%s", r, want)
			}
			// The report is the output; hh's summary is not, so it is on stderr.
			if want := "hh: 5 Hosts, 5 succeeded\n"; r.stderr != want {
				t.Errorf("stderr = %q, want %q", r.stderr, want)
			}
		})
	}
}

// Groups come in the order of their first Host in the Host list, not of who
// finished first or of the output: the odd Host is third, so the group of the
// other four (whose first Host is first) comes first, and the Hosts of a group
// keep their Host list order.
func TestExecJoinPrintsGroupsInTheOrderOfTheirFirstHost(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 5)
	for i, target := range targets {
		if i == 2 {
			e.scriptSSH(target, sshScript{stdout: "odd\n", delay: "0.5"}) // the last to finish
			continue
		}
		e.scriptSSH(target, sshScript{stdout: "even\n"})
	}
	r := e.runSSH(bin, nil, "exec", "web", "--yes", "-j", "--", "true")
	want := "5 Hosts, 2 distinct Results\n" +
		"\n" +
		"web-01.example.internal web-02.example.internal web-04.example.internal web-05.example.internal (4 of 5), exit 0\n" +
		"  even\n" +
		"\n" +
		"web-03.example.internal (1 of 5), exit 0\n" +
		"  odd\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout:\n%s", r, want)
	}
}

// The exit status is part of what makes two Results the same: Hosts that print
// the same and exit differently are different groups, each with its own status,
// and the run exits 6 because some did not succeed.
func TestExecJoinSeparatesHostsThatExitDifferently(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 4)
	for i, status := range []int{0, 3, 0, 4} {
		e.scriptSSH(targets[i], sshScript{stdout: "done\n", exit: status})
	}
	r := e.runSSH(bin, nil, "exec", "web", "--yes", "-j", "--", "deploy")
	want := "4 Hosts, 3 distinct Results\n" +
		"\n" +
		"web-01.example.internal web-03.example.internal (2 of 4), exit 0\n" +
		"  done\n" +
		"\n" +
		"web-02.example.internal (1 of 4), exit 3\n" +
		"  done\n" +
		"\n" +
		"web-04.example.internal (1 of 4), exit 4\n" +
		"  done\n"
	if r.code != 6 || r.stdout != want {
		t.Errorf("got %+v\nwant exit 6 and stdout:\n%s", r, want)
	}
	wantSummary := "hh: 4 Hosts, 2 succeeded\n" +
		"web-02.example.internal: exited 3\n" +
		"web-04.example.internal: exited 4\n"
	if r.stderr != wantSummary {
		t.Errorf("stderr = %q, want %q", r.stderr, wantSummary)
	}
}
