package e2e

import (
	"strings"
	"syscall"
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
// finished first or of the output: the odd Host is first in the list and the
// last to finish, so its group comes first and the group of the other four
// (whose first Host is second) follows. The Hosts of a group keep their Host
// list order. Finishing order is only how the test makes the two orders differ:
// the expected report does not depend on it.
func TestExecJoinPrintsGroupsInTheOrderOfTheirFirstHost(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 5)
	for i, target := range targets {
		if i == 0 {
			e.scriptSSH(target, sshScript{stdout: "odd\n", delay: "0.5"}) // the last to finish
			continue
		}
		e.scriptSSH(target, sshScript{stdout: "even\n"})
	}
	r := e.runSSH(bin, nil, "exec", "web", "--yes", "-j", "--", "true")
	want := "5 Hosts, 2 distinct Results\n" +
		"\n" +
		"web-01.example.internal (1 of 5), exit 0\n" +
		"  odd\n" +
		"\n" +
		"web-02.example.internal web-03.example.internal web-04.example.internal web-05.example.internal (4 of 5), exit 0\n" +
		"  even\n"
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

// stdout and stderr are captured apart and both are part of the Result: Hosts
// that print the same but for ssh's own warning on stderr are different groups
// (the one with the warning does not hide in the group without it), and a
// group's stderr is labelled inside it, after its stdout. Nothing a Host wrote
// on stderr reaches hh's stderr: it is in the report.
func TestExecJoinSeparatesHostsByStderrAndLabelsItInsideTheGroup(t *testing.T) {
	t.Parallel()
	// UNVERIFIED: ssh's warning as remembered, not a recording; the test needs
	// only that it is a line on stderr that some Hosts have and others do not.
	const warning = "Warning: Permanently added '192.0.2.2' (ED25519) to the list of known hosts.\n"
	e, bin, targets := fleetEnv(t, 4)
	e.scriptSSH(targets[0], sshScript{stdout: "ok\n"})
	e.scriptSSH(targets[1], sshScript{stdout: "ok\n", stderr: warning})
	e.scriptSSH(targets[2], sshScript{stdout: "ok\n", stderr: warning})
	e.scriptSSH(targets[3], sshScript{stderr: "disk almost full\n"}) // nothing on stdout
	r := e.runSSH(bin, nil, "exec", "web", "--yes", "-j", "--", "true")
	want := "4 Hosts, 3 distinct Results\n" +
		"\n" +
		"web-01.example.internal (1 of 4), exit 0\n" +
		"  ok\n" +
		"\n" +
		"web-02.example.internal web-03.example.internal (2 of 4), exit 0\n" +
		"  ok\n" +
		"  stderr:\n" +
		"  " + warning +
		"\n" +
		"web-04.example.internal (1 of 4), exit 0\n" +
		"  stderr:\n" +
		"  disk almost full\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout:\n%s", r, want)
	}
	if want := "hh: 4 Hosts, 4 succeeded\n"; r.stderr != want {
		t.Errorf("stderr = %q, want only hh's summary %q", r.stderr, want)
	}
}

// A Host's output is printed only as far as the display cap (8 KiB a stream),
// cut at a line boundary and followed by a marker that counts the bytes left
// out; the cap never decides who is grouped. Hosts whose output is the same
// for the first 8 KiB and differs after it are two groups that print alike,
// each with the marker, and Hosts with the same long output are one group with
// one marker, on stdout or on stderr.
func TestExecJoinCapsTheDisplayButNeverTheGrouping(t *testing.T) {
	t.Parallel()
	// 200 lines of 100 bytes each: 81 whole lines fit in 8192 bytes, which
	// leaves 20000 - 8100 = 11900 bytes out.
	const width, shown = 99, 81
	same := bigLines(200, width, 'a')
	differs := bigLines(200, width, 'a')
	differs[199] = bigLines(200, width, 'b')[199] // the same length, but only the last line differs
	e, bin, targets := fleetEnv(t, 4)
	e.scriptSSH(targets[0], sshScript{stdout: strings.Join(same, "\n") + "\n"})
	e.scriptSSH(targets[1], sshScript{stdout: strings.Join(differs, "\n") + "\n"})
	e.scriptSSH(targets[2], sshScript{stderr: strings.Join(same, "\n") + "\n"})
	e.scriptSSH(targets[3], sshScript{stderr: strings.Join(same, "\n") + "\n"})

	var body strings.Builder
	for _, l := range same[:shown] {
		body.WriteString("  " + l + "\n")
	}
	body.WriteString("  ... [truncated, 11900 more bytes]\n")
	want := "4 Hosts, 3 distinct Results\n" +
		"\n" +
		"web-01.example.internal (1 of 4), exit 0\n" + body.String() +
		"\n" +
		"web-02.example.internal (1 of 4), exit 0\n" + body.String() +
		"\n" +
		"web-03.example.internal web-04.example.internal (2 of 4), exit 0\n" +
		"  stderr:\n" + body.String()
	r := e.runSSH(bin, nil, "exec", "web", "--yes", "-j", "--", "cat", "big")
	if r.code != 0 || r.stdout != want {
		t.Errorf("got exit %d; stdout %d bytes, want %d", r.code, len(r.stdout), len(want))
		t.Logf("stdout lines that are not the lines of a Host's output: %q", notBigLines(r.stdout, same))
	}
}

// notBigLines are the lines of out that are not one of lines, indented, so a
// failure shows what is different without printing 40 KiB.
func notBigLines(out string, lines []string) []string {
	known := map[string]bool{}
	for _, l := range lines {
		known["  "+l] = true
	}
	var got []string
	for _, l := range strings.Split(out, "\n") {
		if !known[l] {
			got = append(got, l)
		}
	}
	return got
}

// The Result kind is part of the key, so "could not connect" never hides in a
// group of "ran fine". A Host with no Address starts no process and prints
// nothing, exactly as a Host that ran and printed nothing does, so only its
// kind tells them apart. (--addr external: web-03 has no external Address.)
func TestExecJoinNeverGroupsAHostWithNoAddressWithHostsThatRan(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "web", "--addr", "external", "--yes", "-j", "--", "true")
	want := "3 Hosts, 2 distinct Results\n" +
		"\n" +
		"web-01.example.internal web-02.example.internal (2 of 3), exit 0\n" +
		"\n" +
		"web-03.example.internal (1 of 3), unreachable\n"
	if r.code != 6 || r.stdout != want {
		t.Errorf("got %+v\nwant exit 6 and stdout:\n%s", r, want)
	}
	// The reason is the summary's to give, once, on stderr.
	wantSummary := "hh: 3 Hosts, 2 succeeded\n" +
		"web-03.example.internal: unreachable: host web-03.example.internal has no external address\n"
	if r.stderr != wantSummary {
		t.Errorf("stderr = %q, want %q", r.stderr, wantSummary)
	}
}

// A Host whose ssh failed (exit 255) is unreachable even when what it printed
// on stderr is the text another Host that ran fine printed: it is its own group,
// reported as unreachable with that stderr under it.
func TestExecJoinNeverGroupsAnSSHFailureWithHostsThatRanEvenWithTheSameStderr(t *testing.T) {
	t.Parallel()
	// UNVERIFIED: ssh's error as remembered, not a recording.
	const refused = "ssh: connect to host 192.0.2.12 port 22: Connection timed out\n"
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stderr: refused})
	e.scriptSSH("web-02.example.internal", sshScript{stderr: refused, exit: 255})
	r := e.runSSH(bin, nil, "exec", "web", "!web-03", "--yes", "-j", "--", "true")
	want := "2 Hosts, 2 distinct Results\n" +
		"\n" +
		"web-01.example.internal (1 of 2), exit 0\n" +
		"  stderr:\n" +
		"  " + refused +
		"\n" +
		"web-02.example.internal (1 of 2), unreachable\n" +
		"  stderr:\n" +
		"  " + refused
	if r.code != 6 || r.stdout != want {
		t.Errorf("got %+v\nwant exit 6 and stdout:\n%s", r, want)
	}
}

// A timed-out Host (--timeout) is not grouped with a Host that finished, even
// though both printed the same before the one was killed; its Result reads as
// the summary's does, and what it had printed is under it.
func TestExecJoinNeverGroupsATimedOutHostWithOneThatFinished(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "partial\n"})
	e.scriptSSHFile("web-01.example.internal", "hang", longSleep)
	e.scriptSSH("web-02.example.internal", sshScript{stdout: "partial\n"})
	r := e.runSSH(bin, nil, "exec", "web", "!web-03", "--yes", "-j", "--timeout", "2s", "--", "true")
	want := "2 Hosts, 2 distinct Results\n" +
		"\n" +
		"web-01.example.internal (1 of 2), timed out after 2s\n" +
		"  partial\n" +
		"\n" +
		"web-02.example.internal (1 of 2), exit 0\n" +
		"  partial\n"
	if r.code != 6 || r.stdout != want {
		t.Errorf("got %+v\nwant exit 6 and stdout:\n%s", r, want)
	}
}

// A stream that ends without a newline is not the same as one that ends with
// one: they are different keys, so they are different groups. The report says
// which is which, or two groups would read alike.
func TestExecJoinSaysWhenAStreamEndsWithoutANewline(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 3)
	e.scriptSSH(targets[0], sshScript{stdout: "ok\n"})
	e.scriptSSH(targets[1], sshScript{stdout: "ok"})
	e.scriptSSH(targets[2], sshScript{stdout: "ok\n", stderr: "oops"})
	r := e.runSSH(bin, nil, "exec", "web", "--yes", "-j", "--", "true")
	want := "3 Hosts, 3 distinct Results\n" +
		"\n" +
		"web-01.example.internal (1 of 3), exit 0\n" +
		"  ok\n" +
		"\n" +
		"web-02.example.internal (1 of 3), exit 0\n" +
		"  ok\n" +
		"  \\ No newline at end of output\n" +
		"\n" +
		"web-03.example.internal (1 of 3), exit 0\n" +
		"  ok\n" +
		"  stderr:\n" +
		"  oops\n" +
		"  \\ No newline at end of output\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout:\n%s", r, want)
	}
}

// Group and join are two ways of showing the output, so asking for both is a
// usage error that names both flags, whichever way each is spelt, and nothing
// runs.
func TestExecGroupWithJoinIsAUsageError(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	for _, flags := range [][]string{{"-g", "-j"}, {"-j", "-g"}, {"--group", "--join"}, {"--join", "-g"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			args := append([]string{"exec", "web", "--yes"}, flags...)
			r := e.runSSH(bin, nil, append(args, "--", "uname")...)
			if r.code != 2 || r.stdout != "" {
				t.Errorf("got %+v", r)
			}
			contains(t, r.stderr, "exec: -g/--group and -j/--join cannot be used together")
			sshNotRun(t, argv)
		})
	}
}

// The usage text names join mode in both its forms. (TestCompletionScriptsCoverUsageText
// then holds both completion scripts to offering --join.)
func TestHelpListsExecJoin(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("--help")
	exec, _, _ := strings.Cut(r.stdout, "  sources [--json]")
	contains(t, exec, "[-j|--join]")
}

// The same Results always print the same report, byte for byte, whichever Host
// finishes first or last and however many run at once. Two runs of the same
// five Results: in one the first Host of each group is the slowest, in the other
// the last, and the second runs one Host at a time.
func TestExecJoinPrintsTheSameBytesForTheSameResultsWhateverTheTiming(t *testing.T) {
	t.Parallel()
	report := func(slow int, extra ...string) result {
		e, bin, targets := fleetEnv(t, 5)
		for i, target := range targets {
			s := sshScript{stdout: "even\n"}
			if i%2 == 1 {
				s = sshScript{stdout: "odd\n", stderr: "note\n"}
			}
			if i == slow {
				s.delay = "0.6"
			}
			e.scriptSSH(target, s)
		}
		args := append([]string{"exec", "web", "--yes", "-j"}, extra...)
		return e.runSSH(bin, nil, append(args, "--", "true")...)
	}
	a, b := report(0), report(4, "-m", "1")
	if a.code != 0 || a.stdout == "" {
		t.Fatalf("got %+v", a)
	}
	if a != b {
		t.Errorf("the reports differ:\n%+v\n%+v", a, b)
	}
}

// A signal during a joined run stops it as in the other modes (the children are
// killed and exit is 130), and the report still prints what is known: the Host
// that finished, and one group for the Hosts that were interrupted, whether
// they were running or never started. With -m 2 over four Hosts: db-01
// finishes, web-01 and web-02 hang, and web-03 never starts.
func TestExecJoinPrintsTheReportWhenInterrupted(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.interruptibleSSH(bin)
	e.scriptSSH("db-01.example.internal", sshScript{stdout: "finished before the signal\n"})
	e.fakeProgram("web-01.example.internal", "hang")
	e.fakeProgram("web-02.example.internal", "hang")

	run := e.startHH(t, bin, nil, "exec", "example", "--yes", "-j", "-m", "2", "--", "uname", "-r")
	e.waitForPids(t, "web-01.example.internal", "web-02.example.internal")
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	r := run.wait()
	want := "4 Hosts, 2 distinct Results\n" +
		"\n" +
		"db-01.example.internal (1 of 4), exit 0\n" +
		"  finished before the signal\n" +
		"\n" +
		"web-01.example.internal web-02.example.internal web-03.example.internal (3 of 4), interrupted\n"
	if r.code != 130 || r.stdout != want {
		t.Errorf("got %+v\nwant exit 130 and stdout:\n%s", r, want)
	}
	e.assertEveryRecordedPidGone(t)
}
