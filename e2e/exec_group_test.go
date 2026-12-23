package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// stepsSSH wraps the fake ssh in binDir so that a target can be scripted with
// steps, which scriptSSH cannot do: it prints a target's stdout and then its
// stderr, so it cannot make two Hosts' lines interleave or put a stderr line
// first. A target with a file fake/script/<target>/steps (see steps) plays it,
// one step a line:
//
//	out TEXT    print TEXT and a newline on stdout
//	err TEXT    the same on stderr
//	part TEXT   print TEXT on stdout with no newline
//	sleep SECS  wait
//	post NAME   create a flag that another run can await
//	await NAME  wait, up to 30s, until the flag exists
//	exit N      exit with status N
//
// Hosts take turns by posting and awaiting flags, so the order of their lines
// does not depend on how long anything takes. Every other run, and every
// `ssh -G` probe, goes to the fake that was in binDir before.
//
// UNVERIFIED: hand-written, not a recording of ssh; it knows only the argv
// shape of an Exec (`-o k=v ... -- target words`).
func (e *env) stepsSSH(binDir string) {
	e.t.Helper()
	base := filepath.Join(binDir, "ssh-base")
	if err := os.Rename(filepath.Join(binDir, "ssh"), base); err != nil {
		e.t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(e.fakeDir(), "sync"), 0o755); err != nil {
		e.t.Fatal(err)
	}
	script := `#!/bin/sh
# UNVERIFIED: hand-written fake, not a recording of ssh.
[ "$1" = "-G" ] && exec '` + base + `' "$@"
d='` + e.fakeDir() + `'
while [ $# -gt 0 ]; do
  case "$1" in -o) shift 2;; --) shift; break;; -*) shift;; *) break;; esac
done
t="${1#*@}"
steps="$d/script/$t/steps"
[ -f "$steps" ] || exec '` + base + `' "$@"
echo "$t" >> "$d/runs.log"
while IFS= read -r step; do
  arg=${step#* }
  case "$step" in
    out\ *) printf '%s\n' "$arg" ;;
    err\ *) printf '%s\n' "$arg" >&2 ;;
    part\ *) printf '%s' "$arg" ;;
    sleep\ *) sleep "$arg" ;;
    post\ *) : > "$d/sync/$arg" ;;
    await\ *)
      i=0
      while [ ! -f "$d/sync/$arg" ] && [ "$i" -lt 300 ]; do sleep 0.1; i=$((i + 1)); done ;;
    exit\ *) exit "$arg" ;;
  esac
done < "$steps"
`
	if err := os.WriteFile(filepath.Join(binDir, "ssh"), []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

// steps scripts what the fake ssh does for target; see stepsSSH.
func (e *env) steps(target string, steps ...string) {
	e.t.Helper()
	dir := filepath.Join(e.fakeDir(), "script", target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "steps"), []byte(strings.Join(steps, "\n")+"\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// section is a heading in group output and the lines under it.
type section struct {
	label string
	lines []string
}

// sections cuts group output into its headings and the lines under each. A
// line before the first heading is a failure of its own, so it gets a section
// with no label.
func sections(out string) []section {
	var got []section
	for _, l := range lines(out) {
		if label, ok := strings.CutPrefix(l, "==> "); ok && strings.HasSuffix(label, " <==") {
			got = append(got, section{label: strings.TrimSuffix(label, " <==")})
			continue
		}
		if len(got) == 0 {
			got = append(got, section{})
		}
		last := &got[len(got)-1]
		last.lines = append(last.lines, l)
	}
	return got
}

// Two Hosts take turns, one line each, so output switches Host after every
// line. Whatever order the lines arrive in, each is whole, sits under the
// heading of its own Host, and a heading appears exactly when the Host changes
// (never twice in a row for one Host).
func TestExecGroupPrintsAHeadingEachTimeTheHostSwitches(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.stepsSSH(bin)
	e.steps("web-01.example.internal",
		"out web-01 line 1", "post a1",
		"await b1", "sleep 0.3", "out web-01 line 2", "post a2",
		"await b2", "sleep 0.3", "out web-01 line 3")
	e.steps("web-02.example.internal",
		"await a1", "sleep 0.3", "out web-02 line 1", "post b1",
		"await a2", "sleep 0.3", "out web-02 line 2", "post b2")
	r := e.runSSH(bin, nil, "exec", "web", "!web-03", "--yes", "-g", "--", "journalctl", "-n", "3")
	if r.code != 0 || r.stderr != "hh: 2 Hosts, 2 succeeded\n" {
		t.Fatalf("got %+v", r)
	}
	got := sections(r.stdout)
	var seen []string
	for i, s := range got {
		if i > 0 && got[i-1].label == s.label {
			t.Errorf("heading %d repeats the heading before it: %q", i, s.label)
		}
		if len(s.lines) == 0 {
			t.Errorf("heading %q has no line under it", s.label)
		}
		host, _, _ := strings.Cut(s.label, ".")
		for _, l := range s.lines {
			if !strings.HasPrefix(l, host+" line ") {
				t.Errorf("under the heading for %q is the line %q", s.label, l)
			}
			seen = append(seen, l)
		}
	}
	slices.Sort(seen)
	want := []string{"web-01 line 1", "web-01 line 2", "web-01 line 3", "web-02 line 1", "web-02 line 2"}
	if !slices.Equal(seen, want) {
		t.Errorf("lines %q, want %q", seen, want)
	}
	if len(got) < 4 {
		t.Errorf("the Hosts took turns but there are %d headings; the output was:\n%s", len(got), r.stdout)
	}
}

// A heading goes only at a line boundary. web-01 is partway through a line
// (no newline yet) while web-02 prints a whole one: web-01's line is shown
// whole, after its end has arrived, and web-02's heading never lands in it.
func TestExecGroupNeverPutsAHeadingInsideALine(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.stepsSSH(bin)
	e.steps("web-01.example.internal",
		"part web-01 half-", "post p1", "await p2", "sleep 0.3", "out done")
	e.steps("web-02.example.internal",
		"await p1", "sleep 0.3", "out web-02 whole line", "post p2")
	r := e.runSSH(bin, nil, "exec", "web", "!web-03", "--yes", "--group", "--", "true")
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	got := sections(r.stdout)
	var seen []string
	for _, s := range got {
		if len(s.lines) != 1 {
			t.Errorf("heading %q has lines %q, want one", s.label, s.lines)
		}
		seen = append(seen, s.lines...)
	}
	slices.Sort(seen)
	if want := []string{"web-01 half-done", "web-02 whole line"}; !slices.Equal(seen, want) {
		t.Errorf("lines %q, want %q; the output was:\n%s", seen, want, r.stdout)
	}
}

// A Host's stdout and stderr lines sit under one heading, and each line is on
// its own stream: the heading and stdout lines on hh's stdout, stderr lines on
// hh's stderr, without a heading or a [label]. web-01's first line is on
// stderr, so its heading comes before a line that is not on stdout.
func TestExecGroupKeepsEachLineOnItsStreamUnderOneHeading(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.stepsSSH(bin)
	e.steps("web-01.example.internal",
		"err web-01 warning 1", "out web-01 output 1", "err web-01 warning 2", "out web-01 output 2")
	e.steps("web-02.example.internal",
		"out web-02 output 1", "err web-02 warning 1")
	r := e.runSSH(bin, nil, "exec", "web", "!web-03", "--yes", "-g", "-m", "1", "--", "true")
	wantOut := "==> web-01.example.internal <==\nweb-01 output 1\nweb-01 output 2\n" +
		"==> web-02.example.internal <==\nweb-02 output 1\n"
	wantErr := "web-01 warning 1\nweb-01 warning 2\nweb-02 warning 1\nhh: 2 Hosts, 2 succeeded\n"
	if r.code != 0 || r.stdout != wantOut || r.stderr != wantErr {
		t.Errorf("got %+v\nwant stdout:\n%s\nwant stderr:\n%s", r, wantOut, wantErr)
	}
}

// A Host that printed nothing has no heading, and one that failed still shows
// what it printed under its heading, with the summary naming it and exit 6, as
// in line mode. With --addr external, web-03 has no Address, so it is
// unreachable and prints nothing; the fake ssh is scripted by Address.
func TestExecGroupHostsWithoutOutputHaveNoHeadingAndAFailedHostStillShows(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("192.0.2.11", sshScript{stdout: "web-01 fine\n"})
	// web-02 (192.0.2.12) succeeds and prints nothing.
	e.scriptSSH("192.0.2.21", sshScript{stdout: "db-01 partial\n", stderr: "db-01 boom\n", exit: 2})
	r := e.runSSH(bin, nil, "exec", "example", "--addr", "external", "--yes", "-g", "-m", "1", "--", "true")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	var labels []string
	for _, s := range sections(r.stdout) {
		labels = append(labels, s.label)
	}
	slices.Sort(labels)
	if want := []string{"db-01.example.internal", "web-01.example.internal"}; !slices.Equal(labels, want) {
		t.Errorf("headings %q, want %q; the output was:\n%s", labels, want, r.stdout)
	}
	contains(t, r.stdout, "==> db-01.example.internal <==\ndb-01 partial\n")
	contains(t, r.stdout, "==> web-01.example.internal <==\nweb-01 fine\n")
	wantSummary := "db-01 boom\n" +
		"hh: 4 Hosts, 2 succeeded\n" +
		"db-01.example.internal: exited 2\n" +
		"web-03.example.internal: unreachable: "
	contains(t, r.stderr, wantSummary)
}

// The usage text names group mode, in both its forms.
func TestHelpListsExecGroup(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("--help")
	contains(t, r.stdout, "-g|--group")
}
