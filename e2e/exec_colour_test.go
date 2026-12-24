package e2e

import (
	"strings"
	"testing"
)

// Colour in hh exec follows sshp's scheme: a Host's label is cyan, what it
// printed on stdout is green and on stderr red, counts are magenta, a success is
// green and a failure red. It follows the terminal and NO_COLOR (spec #424,
// story 27), so there is no flag, and what hh prints to a pipe has none.
//
// The e2e output is never a terminal, so these tests force colour on with
// CLICOLOR_FORCE=1, which colorprofile reads as the terminal's own request.

// The codes sshp uses: 0;3Nm, reset after the text.
const (
	cyan    = "\x1b[0;36m"
	green   = "\x1b[0;32m"
	red     = "\x1b[0;31m"
	magenta = "\x1b[0;35m"
)

// paint is text in colour c, as hh writes it.
func paint(c, text string) string { return c + text + "\x1b[0m" }

var forceColour = []string{"CLICOLOR_FORCE=1"}

// Line mode: the [label] is cyan and the line is green on stdout and red on
// stderr, each painted on its own so a label never colours the text, and an
// empty line has no colour codes in it.
func TestExecLineModeColoursTheLabelAndEachStream(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "hello\n\nbye\n", stderr: "oops\n"})
	label := paint(cyan, "[web-01.example.internal]")
	r := e.runSSH(bin, forceColour, "exec", "web-01", "--", "uname", "-r")
	wantOut := label + " " + paint(green, "hello") + "\n" +
		label + " \n" +
		label + " " + paint(green, "bye") + "\n"
	if r.code != 0 || r.stdout != wantOut {
		t.Errorf("got %+v\nwant stdout %q", r, wantOut)
	}
	wantErr := label + " " + paint(red, "oops") + "\n" +
		"hh: " + paint(magenta, "1") + " Host, " + paint(green, "1") + " succeeded\n"
	if r.stderr != wantErr {
		t.Errorf("stderr = %q\nwant      %q", r.stderr, wantErr)
	}
}

// -a leaves out the label and keeps the colour of the stream.
func TestExecAnonymousLinesAreColouredByStream(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "hello\n", stderr: "oops\n"})
	r := e.runSSH(bin, forceColour, "exec", "web-01", "-a", "--", "uname", "-r")
	if want := paint(green, "hello") + "\n"; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if want := paint(red, "oops") + "\n"; !strings.HasPrefix(r.stderr, want) {
		t.Errorf("stderr = %q, want it to start with %q", r.stderr, want)
	}
}

// Group mode: the heading is cyan, the lines are green and red.
func TestExecGroupModeColoursTheHeadingAndEachStream(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "hello\n"})
	r := e.runSSH(bin, forceColour, "exec", "web-01", "-g", "--", "uname", "-r")
	want := paint(cyan, "==> web-01.example.internal <==") + "\n" + paint(green, "hello") + "\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout %q", r, want)
	}
}

// Join mode: Host names are cyan, counts magenta, a status green for exit 0 and
// red for any other, and the text of a stream is painted as in line mode. The
// indent is not painted.
func TestExecJoinModeColoursNamesCountsStatusAndStreams(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "Linux 6.1\n", stderr: "warning\n"})
	r := e.runSSH(bin, forceColour, "exec", "web-01", "-j", "--", "uname", "-r")
	want := paint(magenta, "1") + " Host, " + paint(magenta, "1") + " distinct Result\n" +
		"\n" +
		paint(cyan, "web-01.example.internal") + " (" + paint(magenta, "1") + " of " + paint(magenta, "1") + "), " + paint(green, "exit 0") + "\n" +
		"  " + paint(green, "Linux 6.1") + "\n" +
		"  " + paint(red, "stderr:") + "\n" +
		"  " + paint(red, "warning") + "\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v\nwant stdout %q", r, want)
	}
}

// A group that failed has a red status, several Hosts of a group are each cyan.
func TestExecJoinModeColoursAFailedStatusRed(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "x\n", exit: 2})
	e.scriptSSH("web-02.example.internal", sshScript{stdout: "x\n", exit: 2})
	r := e.runSSH(bin, forceColour, "exec", "web-01", "web-02", "!web-03", "-j", "--", "false")
	want := paint(cyan, "web-01.example.internal") + " " + paint(cyan, "web-02.example.internal") +
		" (" + paint(magenta, "2") + " of " + paint(magenta, "2") + "), " + paint(red, "exit 2") + "\n"
	contains(t, r.stdout, want)
}

// The summary: the total is magenta and the count of successes green, or red
// when any Host did not succeed. Each failure line names its Host in cyan and
// says why in red.
func TestExecSummaryIsColoured(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "ok\n"})
	ok := e.runSSH(bin, forceColour, "exec", "web-01", "--", "true")
	if want := "hh: " + paint(magenta, "1") + " Host, " + paint(green, "1") + " succeeded\n"; ok.stderr != want {
		t.Errorf("all succeeded: stderr = %q, want %q", ok.stderr, want)
	}

	e.scriptSSH("web-01.example.internal", sshScript{stdout: "partial\n", exit: 2})
	// UNVERIFIED: guessed shape; this stderr text is hand-written, not a recording of ssh.
	e.scriptSSH("web-02.example.internal", sshScript{stderr: "ssh: connect to host web-02.example.internal port 22: Connection refused\n", exit: 255})
	e.scriptSSH("web-03.example.internal", sshScript{stdout: "fine\n"})
	bad := e.runSSH(bin, forceColour, "exec", "web", "--", "uname", "-r")
	want := "hh: " + paint(magenta, "3") + " Hosts, " + paint(red, "1") + " succeeded\n" +
		paint(cyan, "web-01.example.internal") + ": " + paint(red, "exited 2") + "\n" +
		paint(cyan, "web-02.example.internal") + ": " + paint(red, "unreachable") + "\n"
	if bad.code != 6 || !strings.HasSuffix(bad.stderr, want) {
		t.Errorf("with failures: got %+v\nwant stderr to end with %q", bad, want)
	}
}

// Nothing is coloured unless the output is a terminal or colour is forced, and
// NO_COLOR beats everything, whatever its value (no-color.org: any value that is
// not empty), so a pipe, a log file and the demos see plain text.
func TestExecIsPlainWhenColourIsNotAsked(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "hello\n", stderr: "oops\n"})
	for _, c := range []struct {
		name string
		env  []string
	}{
		{"not a terminal", nil},
		{"CLICOLOR_FORCE=0", []string{"CLICOLOR_FORCE=0"}},
		{"NO_COLOR with forced colour", []string{"CLICOLOR_FORCE=1", "NO_COLOR=1"}},
		{"NO_COLOR with any value", []string{"CLICOLOR_FORCE=1", "NO_COLOR=yes"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, mode := range []string{"", "-g", "-j"} {
				args := []string{"exec", "web-01"}
				if mode != "" {
					args = append(args, mode)
				}
				r := e.runSSH(bin, c.env, append(args, "--", "uname", "-r")...)
				if r.code != 0 || strings.Contains(r.stdout, "\x1b") || strings.Contains(r.stderr, "\x1b") {
					t.Errorf("mode %q: got %+v, want no escape codes", mode, r)
				}
			}
		})
	}
}

// --dry-run prints a line to paste into a shell, so it is never coloured, even
// when colour is forced; nor is the line it prints for a Host with no Address.
func TestExecDryRunIsNeverColoured(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	r := e.runSSH(bin, forceColour, "exec", "web", "--dry-run", "--", "uname", "-r")
	if strings.Contains(r.stdout, "\x1b") || strings.Contains(r.stderr, "\x1b") {
		t.Errorf("got %+v, want no escape codes", r)
	}
	contains(t, r.stdout, sshLine(defaultOptions, "web-01.example.internal", "uname -r"))
}
