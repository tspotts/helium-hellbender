package e2e

import (
	"strings"
	"testing"
)

// The layout of the Joined output (--join): a count line, an index with a row
// for each group, then the groups, largest first. A group's Hosts are in columns
// on a terminal and one to a line otherwise; --diff shows how a group's output
// differs from the biggest group's. The bytes of the plain layout are pinned in
// exec_join_test.go; these tests are about what changes with the terminal and
// with the flags.
//
// The e2e output is never a terminal, so a test that needs one sets
// HH_EXEC_TERMINAL_WIDTH, which a binary built with -tags hhtest reads as "stdout
// is a terminal this many columns wide". Colour is a separate thing (see
// exec_colour_test.go), so these terminals are plain.

// indexRow is one row of the index: the count (already padded to the widest
// count), a bar of █ that is 10 wide, then the status padded to the widest
// status (wide), then the preview.
func indexRow(count string, bar int, status string, wide int, preview string) string {
	return "  " + count + "  " + strings.Repeat("█", bar) + strings.Repeat(" ", 10-bar) + "  " +
		status + strings.Repeat(" ", wide-len(status)) + "  " + preview + "\n"
}

// terminal is the environment of a run whose stdout is a terminal of width columns.
func terminal(width string) []string { return []string{"HH_EXEC_TERMINAL_WIDTH=" + width} }

// scriptAll gives every target the same script.
func scriptAll(e *env, targets []string, s sshScript) {
	for _, target := range targets {
		e.scriptSSH(target, s)
	}
}

// On a terminal the Hosts of a group are in columns, as ls prints them: filled
// down and then across, as many columns as fit, each as wide as the longest name
// and two spaces, no space after the last name of a line. When the names and the
// "(k of N), status" do not fit on one line, the status goes on the line after
// the names.
func TestExecJoinPutsTheHostsOfAGroupInColumnsOnATerminal(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 5)
	scriptAll(e, targets, sshScript{stdout: "ok\n"})
	r := e.runSSH(bin, terminal("60"), "exec", "web", "-j", "--", "true")
	want := "5 Hosts, 1 distinct Result\n" +
		"\n" +
		indexRow("5", 10, "exit 0", 6, "ok") +
		"\n" +
		"web-01.example.internal  web-04.example.internal\n" +
		"web-02.example.internal  web-05.example.internal\n" +
		"web-03.example.internal\n" +
		"(5 of 5), exit 0\n" +
		"  ok\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout:\n%s", r, want)
	}
}

// A group whose names and status fit on the line stay on it, as they always
// did, and so does a group of one Host; a terminal narrower than a name is a
// column of one.
func TestExecJoinKeepsAGroupOnOneLineWhenItFitsTheTerminal(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 3)
	e.scriptSSH(targets[0], sshScript{stdout: "ok\n"})
	e.scriptSSH(targets[1], sshScript{stdout: "ok\n"})
	e.scriptSSH(targets[2], sshScript{stdout: "other\n"})
	fits := "web-01.example.internal web-02.example.internal (2 of 3), exit 0\n" // 64 columns
	for _, c := range []struct {
		width string
		want  string
	}{
		{"64", fits},
		{"63", "web-01.example.internal  web-02.example.internal\n(2 of 3), exit 0\n"},
		{"20", "web-01.example.internal\nweb-02.example.internal\n(2 of 3), exit 0\n"},
	} {
		t.Run(c.width, func(t *testing.T) {
			r := e.runSSH(bin, terminal(c.width), "exec", "web", "-j", "--", "true")
			want := c.want + "  ok\n\nweb-03.example.internal (1 of 3), exit 0\n  other\n"
			if r.code != 0 || !strings.HasSuffix(r.stdout, "\n\n"+want) {
				t.Errorf("got %+v\nwant stdout to end with:\n%s", r, want)
			}
		})
	}
}

// --one-per-line keeps the long list on a terminal, even for a group that would
// fit on one line.
func TestExecJoinOnePerLineKeepsTheListOnATerminal(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 5)
	scriptAll(e, targets, sshScript{stdout: "ok\n"})
	r := e.runSSH(bin, terminal("200"), "exec", "web", "-j", "--one-per-line", "--", "true")
	want := "5 Hosts, 1 distinct Result\n" +
		"\n" +
		indexRow("5", 10, "exit 0", 6, "ok") +
		"\n" +
		"web-01.example.internal\n" +
		"web-02.example.internal\n" +
		"web-03.example.internal\n" +
		"web-04.example.internal\n" +
		"web-05.example.internal\n" +
		"(5 of 5), exit 0\n" +
		"  ok\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout:\n%s", r, want)
	}
}

// The index is cut to the terminal's width, not to 80 columns: with 50 there
// are 25 left of the 6-wide status for the preview, 24 characters and a …
func TestExecJoinCutsTheIndexToTheWidthOfTheTerminal(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 1)
	e.scriptSSH(targets[0], sshScript{stdout: strings.Repeat("x", 60) + "\n"})
	r := e.runSSH(bin, terminal("50"), "exec", "web", "-j", "--", "true")
	contains(t, r.stdout, indexRow("1", 10, "exit 0", 6, strings.Repeat("x", 24)+"…"))
}

// The summary of a joined run on a terminal counts the Hosts that failed and
// names none: the report above it has just named them, group by group. Hosts
// that failed print nothing more than the count. With stdout redirected the
// report is not on screen, so the summary keeps a line for each, as ever.
func TestExecJoinSummaryOnATerminalCountsTheFailuresAndNamesNone(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 4)
	for i, status := range []int{0, 3, 0, 4} {
		e.scriptSSH(targets[i], sshScript{stdout: "done\n", exit: status})
	}
	r := e.runSSH(bin, terminal("100"), "exec", "web", "-j", "--", "deploy")
	if want := "hh: 4 Hosts, 2 succeeded, 2 failed\n"; r.code != 6 || r.stderr != want {
		t.Errorf("on a terminal: got %+v\nwant stderr %q", r, want)
	}
	r = e.runSSH(bin, nil, "exec", "web", "-j", "--", "deploy")
	want := "hh: 4 Hosts, 2 succeeded\n" +
		"web-02.example.internal: exited 3\n" +
		"web-04.example.internal: exited 4\n"
	if r.code != 6 || r.stderr != want {
		t.Errorf("redirected: got %+v\nwant stderr %q", r, want)
	}
}

// All succeeded: no "0 failed".
func TestExecJoinSummaryOnATerminalSaysNothingOfFailuresWhenThereAreNone(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 2)
	scriptAll(e, targets, sshScript{stdout: "ok\n"})
	r := e.runSSH(bin, terminal("100"), "exec", "web", "-j", "--", "true")
	if want := "hh: 2 Hosts, 2 succeeded\n"; r.code != 0 || r.stderr != want {
		t.Errorf("got %+v\nwant stderr %q", r, want)
	}
}

// The report cannot say why a Host with no Address never ran: it has no output
// to show, and its status is only "unreachable". That reason is the summary's,
// so a Host that failed that way keeps its line on a terminal too.
func TestExecJoinSummaryOnATerminalKeepsTheReasonTheReportCannotGive(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	r := e.runSSH(bin, terminal("100"), "exec", "web", "--addr", "external", "-j", "--", "true")
	want := "hh: 3 Hosts, 2 succeeded, 1 failed\n" +
		"web-03.example.internal: unreachable: host web-03.example.internal has no external address\n"
	if r.code != 6 || r.stderr != want {
		t.Errorf("got %+v\nwant stderr %q", r, want)
	}
}

// Only the Joined output has a report that names the Hosts: the summary of the
// other modes is the same on a terminal as off it.
func TestExecSummaryOfTheOtherModesIsTheSameOnATerminal(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 2)
	e.scriptSSH(targets[1], sshScript{exit: 3})
	for _, mode := range []string{"-g", ""} {
		args := []string{"exec", "web"}
		if mode != "" {
			args = append(args, mode)
		}
		r := e.runSSH(bin, terminal("100"), append(args, "--", "true")...)
		want := "hh: 2 Hosts, 1 succeeded\nweb-02.example.internal: exited 3\n"
		if r.code != 6 || r.stderr != want {
			t.Errorf("mode %q: got %+v\nwant stderr %q", mode, r, want)
		}
	}
}

// --diff shows each other group's stdout as a diff against the biggest group's:
// the lines that differ, one line of context around them, and a count in place
// of a run of lines that are the same. It is only for stdout of two lines or
// more in the biggest group and a group that printed some; stderr and the
// status are shown as always. The index still shows the first line of each.
func TestExecJoinDiffShowsHowAGroupDiffersFromTheBiggest(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 6)
	base := "a\nb\nc\nd\ne\nf\n"
	for _, i := range []int{0, 1, 2} {
		e.scriptSSH(targets[i], sshScript{stdout: base})
	}
	e.scriptSSH(targets[3], sshScript{stdout: "a\nB\nc\nd\ne\nf\n"})                // one line changed
	e.scriptSSH(targets[4], sshScript{stdout: "a\nb\nc\nd\ne\n", stderr: "note\n"}) // the last line gone, and a note
	e.scriptSSH(targets[5], sshScript{stderr: "cat: big: No such file\n", exit: 1}) // nothing on stdout
	r := e.runSSH(bin, nil, "exec", "web", "-j", "--diff", "--", "cat", "big")
	want := "6 Hosts, 4 distinct Results\n" +
		"\n" +
		indexRow("3", 5, "exit 0", 6, "a (+5 lines)") +
		indexRow("1", 2, "exit 0", 6, "a (+5 lines)") +
		indexRow("1", 2, "exit 0", 6, "a (+4 lines)") +
		indexRow("1", 2, "exit 1", 6, "cat: big: No such file") +
		"\n" +
		"web-01.example.internal\n" +
		"web-02.example.internal\n" +
		"web-03.example.internal\n" +
		"(3 of 6), exit 0\n" +
		"  a\n  b\n  c\n  d\n  e\n  f\n" +
		"\n" +
		"web-04.example.internal (1 of 6), exit 0\n" +
		"  compared with the biggest group (3 Hosts):\n" +
		"    a\n" +
		"  - b\n" +
		"  + B\n" +
		"    c\n" +
		"    … 3 unchanged lines\n" +
		"\n" +
		"web-05.example.internal (1 of 6), exit 0\n" +
		"  compared with the biggest group (3 Hosts):\n" +
		"    … 4 unchanged lines\n" +
		"    e\n" +
		"  - f\n" +
		"  stderr:\n" +
		"  note\n" +
		"\n" +
		"web-06.example.internal (1 of 6), exit 1\n" +
		"  stderr:\n" +
		"  cat: big: No such file\n"
	if r.code != 6 || r.stdout != want {
		t.Errorf("got %+v\nwant exit 6 and stdout:\n%s", r, want)
	}
}

// Without --diff every group's output is shown whole, and with it a biggest
// group of one line has nothing to compare with.
func TestExecJoinDiffIsOffByDefaultAndNeedsTwoLinesToCompareWith(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 3)
	e.scriptSSH(targets[0], sshScript{stdout: "a\nb\nc\n"})
	e.scriptSSH(targets[1], sshScript{stdout: "a\nb\nc\n"})
	e.scriptSSH(targets[2], sshScript{stdout: "a\nX\nc\n"})
	plain := e.runSSH(bin, nil, "exec", "web", "-j", "--", "true")
	contains(t, plain.stdout, "web-03.example.internal (1 of 3), exit 0\n  a\n  X\n  c\n")
	if strings.Contains(plain.stdout, "compared with") {
		t.Errorf("a diff without --diff:\n%s", plain.stdout)
	}

	e.scriptSSH(targets[0], sshScript{stdout: "one\n"})
	e.scriptSSH(targets[1], sshScript{stdout: "one\n"})
	r := e.runSSH(bin, nil, "exec", "web", "-j", "--diff", "--", "true")
	contains(t, r.stdout, "web-03.example.internal (1 of 3), exit 0\n  a\n  X\n  c\n")
	if strings.Contains(r.stdout, "compared with") {
		t.Errorf("a diff against one line:\n%s", r.stdout)
	}
}

// A group that differs from the biggest only in its status or its stderr has the
// same stdout, so there is nothing to diff, and it is shown whole.
func TestExecJoinDiffShowsAGroupWithTheSameStdoutWhole(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 3)
	e.scriptSSH(targets[0], sshScript{stdout: "a\nb\n"})
	e.scriptSSH(targets[1], sshScript{stdout: "a\nb\n"})
	e.scriptSSH(targets[2], sshScript{stdout: "a\nb\n", exit: 2})
	r := e.runSSH(bin, nil, "exec", "web", "-j", "--diff", "--", "true")
	contains(t, r.stdout, "web-03.example.internal (1 of 3), exit 2\n  a\n  b\n")
	if strings.Contains(r.stdout, "compared with") {
		t.Errorf("a diff of equal output:\n%s", r.stdout)
	}
}

// --diff and --one-per-line change how the Joined output is laid out, so
// without -j/--join they mean nothing and are a usage error that says so (and
// nothing runs), as -a is with -g or -j.
func TestExecJoinLayoutFlagsWithoutJoinAreAUsageError(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	for _, c := range []struct {
		args []string
		flag string
	}{
		{[]string{"--diff"}, "--diff"},
		{[]string{"--one-per-line"}, "--one-per-line"},
		{[]string{"-d"}, "--diff"},
		{[]string{"-1"}, "--one-per-line"},
		{[]string{"-g", "--diff"}, "--diff"},
		{[]string{"-g", "--one-per-line"}, "--one-per-line"},
	} {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			r := e.runSSH(bin, nil, append(append([]string{"exec", "web"}, c.args...), "--", "uname")...)
			if r.code != 2 || r.stdout != "" {
				t.Errorf("got %+v", r)
			}
			contains(t, r.stderr, "exec: "+c.flag+" needs -j/--join")
			sshNotRun(t, argv)
		})
	}
}

// -d is --diff and -1 is --one-per-line, alone, after -j and in a cluster: each
// spelling gives the output of the long one.
func TestExecJoinLayoutShortFlagsAreTheLongOnes(t *testing.T) {
	t.Parallel()
	e, bin, targets := fleetEnv(t, 5)
	for i, target := range targets {
		out := "a\nb\nc\n"
		if i == 4 {
			out = "a\nB\nc\n"
		}
		e.scriptSSH(target, sshScript{stdout: out})
	}
	for _, c := range []struct {
		short, long []string
	}{
		{[]string{"-j", "-d"}, []string{"-j", "--diff"}},
		{[]string{"-jd"}, []string{"-j", "--diff"}},
		{[]string{"-j", "-1"}, []string{"-j", "--one-per-line"}},
		{[]string{"-j1"}, []string{"-j", "--one-per-line"}},
		{[]string{"-1j"}, []string{"-j", "--one-per-line"}},
		{[]string{"-jd1"}, []string{"-j", "--diff", "--one-per-line"}},
	} {
		t.Run(strings.Join(c.short, " "), func(t *testing.T) {
			run := func(flags []string) result {
				return e.runSSH(bin, terminal("200"), append(append([]string{"exec", "web"}, flags...), "--", "cat", "f")...)
			}
			got, want := run(c.short), run(c.long)
			if got != want {
				t.Errorf("%v:\ngot  %+v\nwant %+v (as %v)", c.short, got, want, c.long)
			}
			if want.code != 6 && want.code != 0 || want.stdout == "" {
				t.Errorf("the long form %v gave %+v, a test that compares nothing", c.long, want)
			}
		})
	}
}
