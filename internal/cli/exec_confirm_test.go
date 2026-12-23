package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The confirmation prompt is the one part of exec that needs a terminal, so
// these tests force the isTTY hook and put the answer on a pipe that stands in
// for stdin. Every path without a terminal is tested through the binary in
// e2e/exec_confirm_test.go.

// execInv is three Hosts. web-03 has no Address, so --addr external cannot
// resolve it.
const execInv = `web-01.example.internal ansible_host=192.0.2.11
web-02.example.internal ansible_host=192.0.2.12
web-03.example.internal
`

// fleetInv is n Hosts, web-01 to web-<n>.example.internal.
func fleetInv(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "web-%02d.example.internal ansible_host=192.0.2.%d\n", i, i)
	}
	return b.String()
}

// execPromptEnv syncs the inventory inv, puts a fake ssh first on PATH, makes
// the process look as if it had a terminal, and makes input what hh reads from
// stdin (after it, EOF). It returns a func that gives the argv of every run of
// the fake ssh as one line each, sorted, each word in brackets (see sshArgv).
//
// The ssh config probe is off so the fake runs only for an Exec.
func execPromptEnv(t *testing.T, inv, input string) (runs func() []string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	invPath := filepath.Join(root, "inv.ini")
	if err := os.WriteFile(invPath, []byte(inv), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(root, "config.toml")
	if err := os.WriteFile(cfg, []byte("[settings]\nprobe_ssh_config = false\n"+
		"[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\""+invPath+"\"]\n"+invT()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HH_CONFIG", cfg)
	if code, _, errs := connectWith("sync"); code != 0 {
		t.Fatalf("sync: %d %s", code, errs)
	}

	bin, log := filepath.Join(root, "bin"), filepath.Join(root, "runs.log")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// UNVERIFIED: hand-written fake, not a recording of ssh. It records its argv,
	// each word in brackets.
	// One write per run, so runs that overlap do not mix their lines.
	script := "#!/bin/sh\nl=\nfor a in \"$@\"; do l=\"$l[$a]\"; done\necho \"$l\" >> '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(input); err != nil {
		t.Fatal(err)
	}
	w.Close()
	oldTTY, oldStdin := isTTY, os.Stdin
	isTTY, os.Stdin = func() bool { return true }, r
	t.Cleanup(func() {
		isTTY, os.Stdin = oldTTY, oldStdin
		r.Close()
	})

	return func() []string {
		b, _ := os.ReadFile(log)
		if len(b) == 0 {
			return nil
		}
		got := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		slices.Sort(got)
		return got
	}
}

// sshArgv is the argv hh gives ssh for one Host with hh's default options, as
// the fake records it: each word in brackets.
func sshArgv(target string, remote ...string) string {
	words := append([]string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--", target}, remote...)
	return "[" + strings.Join(words, "][") + "]"
}

// The question names the Remote command (each word quoted as --dry-run prints
// it), how many Hosts there are and which, and "y" runs it on all of them.
func TestExecPromptShowsTheRemoteCommandAndTheHostsAndYRuns(t *testing.T) {
	runs := execPromptEnv(t, execInv, "y\n")
	code, out, errs := connectWith("exec", "web", "--", "sh", "-c", "ps | wc -l")
	if code != 0 || out != "" {
		t.Errorf("%d %q %q", code, out, errs)
	}
	want := "Remote command: sh -c 'ps | wc -l'\n" +
		"3 Hosts:\n" +
		"  web-01.example.internal\n" +
		"  web-02.example.internal\n" +
		"  web-03.example.internal\n" +
		"Run on 3 Hosts? [y/N] " +
		"hh: 3 Hosts, 3 succeeded\n" // the question does not end in a newline: the answer's Enter does
	if errs != want {
		t.Errorf("stderr:\n%q\nwant:\n%q", errs, want)
	}
	wantRuns := []string{
		sshArgv("web-01.example.internal", "sh", "-c", "ps | wc -l"),
		sshArgv("web-02.example.internal", "sh", "-c", "ps | wc -l"),
		sshArgv("web-03.example.internal", "sh", "-c", "ps | wc -l"),
	}
	if got := runs(); !slices.Equal(got, wantRuns) {
		t.Errorf("ssh ran with\n%q\nwant\n%q", got, wantRuns)
	}
}

// A Host that cannot be resolved is counted and named like the others in the
// question; it has no ssh to run, and is an unreachable Result.
func TestExecPromptCountsAHostWithNoAddress(t *testing.T) {
	runs := execPromptEnv(t, execInv, "y\n")
	code, _, errs := connectWith("exec", "web", "--addr", "external", "--", "uname", "-r")
	if code != ExitExecFailed {
		t.Errorf("exit = %d, want %d", code, ExitExecFailed)
	}
	for _, want := range []string{"3 Hosts:\n", "  web-03.example.internal\n", "Run on 3 Hosts? [y/N] "} {
		if !strings.Contains(errs, want) {
			t.Errorf("the question lacks %q:\n%s", want, errs)
		}
	}
	wantRuns := []string{
		sshArgv("192.0.2.11", "uname", "-r"),
		sshArgv("192.0.2.12", "uname", "-r"),
	}
	if got := runs(); !slices.Equal(got, wantRuns) {
		t.Errorf("ssh ran with\n%q\nwant\n%q", got, wantRuns)
	}
}

// --yes and --dry-run never ask, even on a terminal, and they do not read what
// is waiting on stdin.
func TestExecYesAndDryRunNeverAsk(t *testing.T) {
	runs := execPromptEnv(t, execInv, "n\n")

	code, out, errs := connectWith("exec", "web-01", "--dry-run", "--", "uname", "-r")
	if want := "ssh -o BatchMode=yes -o ConnectTimeout=10 -- web-01.example.internal uname -r\n"; code != 0 || out != want || errs != "" {
		t.Errorf("--dry-run: %d %q %q, want stdout %q", code, out, errs, want)
	}
	if got := runs(); got != nil {
		t.Errorf("--dry-run ran ssh with %q", got)
	}

	code, out, errs = connectWith("exec", "web-01", "--yes", "--", "uname", "-r")
	if code != 0 || out != "" || errs != "hh: 1 Host, 1 succeeded\n" {
		t.Errorf("--yes: %d %q %q", code, out, errs)
	}
	if got, want := runs(), []string{sshArgv("web-01.example.internal", "uname", "-r")}; !slices.Equal(got, want) {
		t.Errorf("--yes ran ssh with %q, want %q", got, want)
	}
}

// "y" and "yes" in any case run it, and a line's own spaces and newline do not matter.
func TestExecPromptYesInAnyCaseRuns(t *testing.T) {
	for _, answer := range []string{"y\n", "Y\n", "yes\n", "YES\n", "Yes\n", " yes \n", "y\r\n"} {
		t.Run(fmt.Sprintf("%q", answer), func(t *testing.T) {
			runs := execPromptEnv(t, execInv, answer)
			code, out, errs := connectWith("exec", "web-01", "--", "uname", "-r")
			if code != 0 || out != "" || !strings.HasSuffix(errs, "hh: 1 Host, 1 succeeded\n") {
				t.Errorf("%d %q %q", code, out, errs)
			}
			if got, want := runs(), []string{sshArgv("web-01.example.internal", "uname", "-r")}; !slices.Equal(got, want) {
				t.Errorf("ssh ran with %q, want %q", got, want)
			}
		})
	}
}

// Only y and yes run it. Anything else, an empty line and the end of input
// included, runs nothing, says so on stderr and exits 1, as a cancelled Picker
// does.
func TestExecPromptAnythingElseCancelsAndRunsNothing(t *testing.T) {
	const question = "Remote command: uname -r\n1 Host:\n  web-01.example.internal\nRun on 1 Host? [y/N] "
	for _, c := range []struct {
		name  string
		input string
		want  string // stderr
	}{
		{"an empty line", "\n", question + "hh: cancelled\n"},
		{"n", "n\n", question + "hh: cancelled\n"},
		{"no", "no\n", question + "hh: cancelled\n"},
		{"maybe", "maybe\n", question + "hh: cancelled\n"},
		{"y and more", "yes please\n", question + "hh: cancelled\n"},
		// Nobody pressed Enter, so the terminal's cursor is still on the question.
		{"the end of input", "", question + "\nhh: cancelled\n"},
		{"the end of input after some text", "ye", question + "\nhh: cancelled\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			runs := execPromptEnv(t, execInv, c.input)
			code, out, errs := connectWith("exec", "web-01", "--", "uname", "-r")
			if code != ExitError || out != "" || errs != c.want {
				t.Errorf("%d %q\nstderr: %q\nwant:   %q", code, out, errs, c.want)
			}
			if got := runs(); got != nil {
				t.Errorf("ssh ran with %q", got)
			}
		})
	}
}

// The question names at most ten Hosts and counts the rest, but its count is of
// every Host, and every Host runs.
func TestExecPromptListsTenHostsThenCountsTheRest(t *testing.T) {
	for _, c := range []struct {
		hosts int
		want  string // after the "N Hosts:" line, before the last line
	}{
		{10, ""},
		{11, "  +1 more\n"},
		{12, "  +2 more\n"},
	} {
		t.Run(fmt.Sprintf("%d Hosts", c.hosts), func(t *testing.T) {
			runs := execPromptEnv(t, fleetInv(c.hosts), "y\n")
			code, _, errs := connectWith("exec", "web", "--", "uptime")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, errs)
			}
			var want strings.Builder
			fmt.Fprintf(&want, "Remote command: uptime\n%d Hosts:\n", c.hosts)
			for i := 1; i <= 10; i++ {
				fmt.Fprintf(&want, "  web-%02d.example.internal\n", i)
			}
			want.WriteString(c.want)
			fmt.Fprintf(&want, "Run on %d Hosts? [y/N] hh: %d Hosts, %d succeeded\n", c.hosts, c.hosts, c.hosts)
			if errs != want.String() {
				t.Errorf("stderr:\n%s\nwant:\n%s", errs, want.String())
			}
			if got := runs(); len(got) != c.hosts {
				t.Errorf("ssh ran %d times, want %d", len(got), c.hosts)
			}
		})
	}
}

// The question is asked on stderr and answered on stdin, so it needs both to be
// terminals; the usage error that says it cannot be asked names the one that is
// not, so that `hh exec web -- cmd 2>log` is not told its stdin is the problem.
func TestExecGateErrorNamesWhichOfStdinAndStderrIsNotATerminal(t *testing.T) {
	for _, c := range []struct {
		name          string
		stdin, stderr bool // is a terminal
		want          string
	}{
		{"neither", false, false, "stdin and stderr are not terminals"},
		{"stdin only", false, true, "stdin is not a terminal"},
		{"stderr only", true, false, "stderr is not a terminal"},
	} {
		t.Run(c.name, func(t *testing.T) {
			runs := execPromptEnv(t, execInv, "")
			// execPromptEnv fakes a terminal; this is the real rule on faked fds.
			isTTY = func() bool { return stdinIsTerminal() && stderrIsTerminal() }
			oldIn, oldErr := stdinIsTerminal, stderrIsTerminal
			stdinIsTerminal, stderrIsTerminal = func() bool { return c.stdin }, func() bool { return c.stderr }
			t.Cleanup(func() { stdinIsTerminal, stderrIsTerminal = oldIn, oldErr })

			code, out, errs := connectWith("exec", "web-01", "--", "uname", "-r")
			if code != ExitUsage || out != "" {
				t.Errorf("%d %q %q, want a usage error", code, out, errs)
			}
			if !strings.Contains(errs, "but "+c.want+" ") {
				t.Errorf("stderr %q does not say %q", errs, c.want)
			}
			for _, want := range []string{"--yes", "exec_confirm = false"} {
				if !strings.Contains(errs, want) {
					t.Errorf("stderr %q does not name %q", errs, want)
				}
			}
			if got := runs(); got != nil {
				t.Errorf("ssh ran with %q", got)
			}
		})
	}
}

// Resolving a Host can run `ssh -G` (once for its name and once for each alias),
// and an Exec resolves every Host before it asks or prints anything, so doing it
// one Host after another leaves hh silent for as long as all the probes take.
// Hosts are resolved several at a time. The fake probe returns only once three
// probes are in flight at once, or after 300 ms (goroutines, not processes, so
// that is long): with one Host at a time the peak stays at one.
func TestExecResolvesSeveralHostsAtOnce(t *testing.T) {
	runs := execPromptEnv(t, fleetInv(6), "")
	var inflight, peak atomic.Int32
	reached := make(chan struct{})
	var once sync.Once
	old := probeSSH
	probeSSH = func(argv []string) ([]byte, error) {
		n := inflight.Add(1)
		defer inflight.Add(-1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		if n >= 3 {
			once.Do(func() { close(reached) })
		}
		select {
		case <-reached:
		case <-time.After(300 * time.Millisecond):
		}
		// UNVERIFIED: guessed shape (a short `ssh -G` output), as in fakeProbe.
		return []byte("hostname " + argv[len(argv)-1] + "\n"), nil
	}
	t.Cleanup(func() { probeSSH = old })

	code, _, errs := connectWith("--probe-ssh-config", "exec", "web", "--yes", "--", "uptime")
	if code != 0 || errs != "hh: 6 Hosts, 6 succeeded\n" {
		t.Errorf("%d %q", code, errs)
	}
	if got := peak.Load(); got < 3 {
		t.Errorf("at most %d probes were in flight at once, want Hosts resolved several at a time", got)
	}
	if got := runs(); len(got) != 6 {
		t.Errorf("ssh ran %d times, want 6: %q", len(got), got)
	}
}
