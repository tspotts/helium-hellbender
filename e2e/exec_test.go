package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// execInv is the fleet these tests ask about. An ansible_host is an Address
// whose kind comes from its value, and 192.0.2.0/24 is not a private range, so
// these are external Addresses. web-03 has no ansible_host, so it has none.
const execInv = `web-01.example.internal ansible_host=192.0.2.11
web-02.example.internal ansible_host=192.0.2.12
web-03.example.internal
db-01.example.internal ansible_host=192.0.2.21
`

// execEnv is an env with the Hosts above synced, a fake ssh first on PATH, and
// settings (a "[settings]" table or "") at the top of the config.
func execEnv(t *testing.T, settings string) (e *env, binDir, argvFile string) {
	t.Helper()
	e = newEnv(t)
	e.writeConfig(settings + "[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" +
		e.writeFile("inv.ini", execInv) + "\"]\n" + invT())
	binDir, argvFile = e.fakeSSH()
	e.perTargetSSH()
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e, binDir, argvFile
}

// fakeDir is where the fake ssh records each run and finds what it is scripted
// to do for each target (see fakeSSH).
func (e *env) fakeDir() string { return filepath.Join(e.root, "fake") }

// perTargetSSH makes the fake ssh act per target, which an Exec needs.
func (e *env) perTargetSSH() {
	e.t.Helper()
	for _, d := range []string{"argv", "stdin", "script", "inflight"} {
		if err := os.MkdirAll(filepath.Join(e.fakeDir(), d), 0o755); err != nil {
			e.t.Fatal(err)
		}
	}
}

// sshScript is what the fake ssh does when run for one target: what it prints,
// the status it exits with, and how many seconds it sleeps first.
type sshScript struct {
	stdout, stderr string
	exit           int
	delay          string
}

func (e *env) scriptSSH(target string, s sshScript) { e.scriptSSHSuffix(target, "", s) }

// scriptSSHRun is scriptSSH for the Nth run of target only (1 is the first); it
// beats the plain script. An exit of 0 is not written, so a run that must
// succeed after one that did not takes the plain script's (no exit).
func (e *env) scriptSSHRun(target string, n int, s sshScript) {
	e.scriptSSHSuffix(target, "."+strconv.Itoa(n), s)
}

func (e *env) scriptSSHSuffix(target, suffix string, s sshScript) {
	e.t.Helper()
	dir := filepath.Join(e.fakeDir(), "script", target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	files := map[string]string{"stdout": s.stdout, "stderr": s.stderr, "delay": s.delay}
	if s.exit != 0 {
		files["exit"] = strconv.Itoa(s.exit)
	}
	for name, content := range files {
		if content == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name+suffix), []byte(content), 0o644); err != nil {
			e.t.Fatal(err)
		}
	}
}

// sshNotRun fails the test if the fake ssh ran: it writes argvFile on every run
// except an `ssh -G` probe (see fakeSSH), so the file exists only after one.
func sshNotRun(t *testing.T, argvFile string) {
	t.Helper()
	if _, err := os.Stat(argvFile); err == nil {
		t.Error("ssh was executed")
	}
}

// sshRuns is the target of every run of the fake ssh, sorted.
func (e *env) sshRuns() []string {
	b, _ := os.ReadFile(filepath.Join(e.fakeDir(), "runs.log"))
	runs := lines(string(b))
	slices.Sort(runs)
	return runs
}

// sshArgv is the argv the fake ssh recorded for target, without the program name.
func (e *env) sshArgv(target string) []string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.fakeDir(), "argv", target))
	if err != nil {
		e.t.Fatalf("the fake ssh recorded no argv for %s: %v", target, err)
	}
	return lines(string(b))
}

// sshStdin is what the fake ssh read from its stdin when run for target.
func (e *env) sshStdin(target string) string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.fakeDir(), "stdin", target))
	if err != nil {
		e.t.Fatalf("the fake ssh recorded no stdin for %s: %v", target, err)
	}
	return string(b)
}

// sshPeak is the most runs of the fake ssh any run saw in flight at its start.
func (e *env) sshPeak() int {
	b, _ := os.ReadFile(filepath.Join(e.fakeDir(), "inflight.log"))
	peak := 0
	for _, l := range lines(string(b)) {
		n, err := strconv.Atoi(l)
		if err != nil {
			e.t.Fatalf("inflight.log: %v", err)
		}
		peak = max(peak, n)
	}
	return peak
}

// sshLine is what `hh exec --dry-run` prints for one Host: hh's default
// options, any more, then -- and the target and the Remote command's words.
func sshLine(options, target, remote string) string {
	return "ssh " + options + " -- " + target + " " + remote + "\n"
}

const defaultOptions = "-o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none"

func TestExecDryRunPrintsOneSSHLinePerMatchingHost(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "web", "--dry-run", "--", "uname", "-r")
	want := sshLine(defaultOptions, "web-01.example.internal", "uname -r") +
		sshLine(defaultOptions, "web-02.example.internal", "uname -r") +
		sshLine(defaultOptions, "web-03.example.internal", "uname -r")
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Fatalf("got %+v\nwant stdout:\n%s", r, want)
	}
	sshNotRun(t, argv)
}

// The Query means what it means to `hh search`: Negation, and more than one Term.
func TestExecQueryIsTheSearchQuery(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "--dry-run", "example", "!web-02", "!db", "--", "id")
	want := sshLine(defaultOptions, "web-01.example.internal", "id") +
		sshLine(defaultOptions, "web-03.example.internal", "id")
	if r.code != 0 || r.stdout != want {
		t.Fatalf("got %+v\nwant stdout:\n%s", r, want)
	}
}

// Pasting the printed line into a shell must run the same argv, and what
// follows -- is never read by hh or by ssh as an option.
func TestExecDryRunLineIsPasteableAndRunsTheSameArgv(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	for _, c := range []struct {
		name   string
		remote []string
		want   string // the Remote command as it appears in the line
	}{
		{"several words", []string{"uname", "-r"}, "uname -r"},
		{"a word with a space", []string{"echo", "a b"}, "echo 'a b'"},
		{"a dollar sign", []string{"echo", "$HOME"}, "echo '$HOME'"},
		{"a star", []string{"ls", "*"}, "ls '*'"},
		{"a single quote", []string{"echo", "it's"}, `echo 'it'\''s'`},
		{"a double quote", []string{"echo", `say "hi"`}, `echo 'say "hi"'`},
		{"a pipe in one word", []string{"sh", "-c", "ps | wc -l"}, "sh -c 'ps | wc -l'"},
		{"a first word starting with a dash", []string{"-n", "--bogus", "-o", "Port=2222"}, "-n --bogus -o Port=2222"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_ = os.Remove(argv)
			r := e.runSSH(bin, nil, append([]string{"exec", "web-01", "--dry-run", "--"}, c.remote...)...)
			want := sshLine(defaultOptions, "web-01.example.internal", c.want)
			if r.code != 0 || r.stdout != want {
				t.Fatalf("got %+v\nwant stdout: %s", r, want)
			}

			cmd := exec.Command("sh", "-c", strings.TrimSuffix(r.stdout, "\n"))
			cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("pasting the line: %v\n%s", err, out)
			}
			b, err := os.ReadFile(argv)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
			wantArgv := append([]string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", "web-01.example.internal"}, c.remote...)
			if !slices.Equal(got, wantArgv) {
				t.Errorf("pasted line ran argv %q, want %q", got, wantArgv)
			}
		})
	}
}

func TestExecDryRunSSHOptions(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	for _, c := range []struct {
		name  string
		flags []string
		want  string // the options in the line
	}{
		{"none", nil, defaultOptions},
		{"ConnectTimeout replaces hh's", []string{"-o", "ConnectTimeout=5"}, "-o BatchMode=yes -o RequestTTY=no -o RemoteCommand=none -o ConnectTimeout=5"},
		{"the key is compared case-insensitively", []string{"-o", "connecttimeout=5"}, "-o BatchMode=yes -o RequestTTY=no -o RemoteCommand=none -o connecttimeout=5"},
		{"the key may end at a space", []string{"-o", "ConnectTimeout 5"}, "-o BatchMode=yes -o RequestTTY=no -o RemoteCommand=none -o 'ConnectTimeout 5'"},
		{"BatchMode replaces hh's", []string{"-o", "batchmode=no"}, "-o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none -o batchmode=no"},
		{"another option follows hh's defaults", []string{"-o", "StrictHostKeyChecking=accept-new"}, defaultOptions + " -o StrictHostKeyChecking=accept-new"},
		{"two options keep their order", []string{"-o", "ServerAliveInterval=5", "--option", "StrictHostKeyChecking=accept-new"},
			defaultOptions + " -o ServerAliveInterval=5 -o StrictHostKeyChecking=accept-new"},
		{"one key given twice is kept twice", []string{"-o", "IdentityFile=a", "-o", "IdentityFile=b"},
			defaultOptions + " -o IdentityFile=a -o IdentityFile=b"},
		{"-q is ssh's own -q, before hh's defaults", []string{"-q"}, "-q " + defaultOptions},
		{"--quiet is -q", []string{"--quiet"}, "-q " + defaultOptions},
		{"-q comes first wherever it is written", []string{"-o", "StrictHostKeyChecking=accept-new", "-q"},
			"-q " + defaultOptions + " -o StrictHostKeyChecking=accept-new"},
		{"-q beside a replaced default", []string{"-q", "-o", "ConnectTimeout=5"}, "-q -o BatchMode=yes -o RequestTTY=no -o RemoteCommand=none -o ConnectTimeout=5"},
	} {
		t.Run(c.name, func(t *testing.T) {
			args := append([]string{"exec", "web-01"}, c.flags...)
			r := e.runSSH(bin, nil, append(args, "--dry-run", "--", "uname", "-r")...)
			want := sshLine(c.want, "web-01.example.internal", "uname -r")
			if r.code != 0 || r.stdout != want {
				t.Fatalf("got %+v\nwant stdout: %s", r, want)
			}
		})
	}
}

// Each Host goes through Connect's rules, so it gets the target `hh <query>
// --dry-run` would connect to.
func TestExecChoosesTheTargetConnectWould(t *testing.T) {
	t.Parallel()
	const preferExternal = "[settings]\naddress_preference = [\"external\"]\n"
	for _, c := range []struct {
		name     string
		settings string
		gconf    string   // what `ssh -G web-01.example.internal` adds
		flags    []string // before the Query
		query    string
		want     string // the target in the line
		probed   bool
	}{
		{"the FQDN by default", "", "", nil, "web-01", "web-01.example.internal", true},
		{"address_preference", preferExternal, "", nil, "web-01", "192.0.2.11", true},
		{"a name-specific ssh config block beats address_preference", preferExternal, "user alice\n", nil, "web-01", "web-01.example.internal", true},
		{"probe_ssh_config off", preferExternal + "probe_ssh_config = false\n", "user alice\n", nil, "web-01", "192.0.2.11", false},
		{"--addr external", "", "user alice\n", []string{"--addr", "external"}, "web-01", "192.0.2.11", false},
		{"--addr name", "", "", []string{"--addr", "name"}, "web-01", "web-01.example.internal", true},
		{"--addr literal", "", "", []string{"--addr", "192.0.2.99"}, "web-01", "192.0.2.99", false},
		{"user@ on the first Term", "", "", nil, "root@web-01", "root@web-01.example.internal", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin, _ := execEnv(t, c.settings)
			if c.gconf != "" {
				e.gconf("web-01.example.internal", c.gconf)
			}

			args := append(append([]string{"exec"}, c.flags...), c.query, "--dry-run", "--", "uname", "-r")
			r := e.runSSH(bin, nil, args...)
			if want := sshLine(defaultOptions, c.want, "uname -r"); r.code != 0 || r.stdout != want {
				t.Fatalf("got %+v\nwant stdout: %s", r, want)
			}
			if n := e.probeCount(); (n > 0) != c.probed {
				t.Errorf("ssh config probes = %d, want some: %v", n, c.probed)
			}
			if strings.HasPrefix(c.query, "root@") {
				b, _ := os.ReadFile(filepath.Join(e.root, "probes.txt"))
				contains(t, string(b), "-G -- root@web-01.example.internal")
			}

			// The same target Connect picks for the same Host.
			conn := e.runSSH(bin, nil, append(append([]string{}, c.flags...), "--dry-run", c.query)...)
			if conn.stdout != "ssh "+c.want+"\n" {
				t.Errorf("Connect printed %q, so exec and Connect disagree", conn.stdout)
			}
		})
	}
}

// A Host with no Address is reported and skipped; the others still print.
func TestExecHostWithNoAddressIsUnreachableAndTheOthersStillPrint(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "web", "--addr", "external", "--dry-run", "--", "uname", "-r")
	want := sshLine(defaultOptions, "192.0.2.11", "uname -r") + sshLine(defaultOptions, "192.0.2.12", "uname -r")
	if r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	contains(t, r.stderr, "web-03.example.internal: unreachable: ")
	contains(t, r.stderr, "no external address")
	sshNotRun(t, argv)
}

func TestExecUsageErrors(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	for _, c := range []struct {
		name string
		args []string
		want string // in stderr
	}{
		{"no --", []string{"exec", "web", "uname", "-r"}, "exec: missing --"},
		{"no Terms", []string{"exec", "--dry-run", "--", "uname"}, "exec: no Terms"},
		{"nothing after --", []string{"exec", "web", "--dry-run", "--"}, "exec: nothing after --"},
		{"an unknown flag", []string{"exec", "web", "--bogus", "--", "uname"}, `exec: unknown flag "--bogus"`},
		{"a Term starting with -", []string{"exec", "web", "-x", "--", "uname"}, `exec: unknown flag "-x"`},
		{"-o without a value", []string{"exec", "web", "-o", "--", "uname"}, "exec: -o needs a value"},
		{"--addr without a value", []string{"exec", "web", "--addr", "--", "uname"}, "exec: --addr needs a value"},
		{"-m without a value", []string{"exec", "web", "-m", "--", "uname"}, "exec: -m needs a value"},
		{"-m 0", []string{"exec", "web", "-m", "0", "--", "uname"}, `exec: -m needs a number of at least 1, got "0"`},
		{"--max-jobs negative", []string{"exec", "web", "--max-jobs", "-2", "--", "uname"}, `exec: --max-jobs needs a number of at least 1, got "-2"`},
		{"-m not a number", []string{"exec", "web", "-m", "many", "--", "uname"}, `exec: -m needs a number of at least 1, got "many"`},
		// Every job would go to the one address, so a command that is not safe to
		// repeat would run on one machine as many times as there are Hosts.
		{"a literal --addr with several Hosts", []string{"exec", "web", "--addr", "192.0.2.99", "--", "uname"}, "exec: --addr 192.0.2.99 is one address, but the Query matches 3 Hosts"},
		{"a literal --addr with several Hosts, dry run", []string{"exec", "web", "--addr", "192.0.2.99", "--dry-run", "--", "uname"}, "exec: --addr 192.0.2.99 is one address, but the Query matches 3 Hosts"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := e.runSSH(bin, nil, c.args...)
			if r.code != 2 || r.stdout != "" {
				t.Fatalf("got %+v", r)
			}
			contains(t, r.stderr, c.want)
			sshNotRun(t, argv)
		})
	}
}

func TestExecNoMatchExits3(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "nonesuch", "--dry-run", "--", "uname")
	if r.code != 3 || r.stdout != "" {
		t.Fatalf("got %+v", r)
	}
	contains(t, r.stderr, "no match")
}

// The Remote command runs once on every matching Host, each time
// with the argv --dry-run prints for it, and no run reads hh's stdin.
func TestExecRunsTheRemoteCommandOncePerMatchingHost(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		args []string            // after "exec"
		want map[string][]string // the argv recorded for each target the fake ran for
	}{
		{"the dry-run argv", []string{"web", "--", "uname", "-r"}, map[string][]string{
			"web-01.example.internal": {"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", "web-01.example.internal", "uname", "-r"},
			"web-02.example.internal": {"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", "web-02.example.internal", "uname", "-r"},
			"web-03.example.internal": {"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", "web-03.example.internal", "uname", "-r"},
		}},
		{"options, and a Remote command starting with a dash", []string{"web-01", "-o", "ConnectTimeout=5", "-o", "Port=2222", "--", "-n", "--bogus"}, map[string][]string{
			"web-01.example.internal": {"-o", "BatchMode=yes", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "-o", "ConnectTimeout=5", "-o", "Port=2222", "--", "web-01.example.internal", "-n", "--bogus"},
		}},
		{"user@ on the first Term", []string{"root@web-02", "--", "id"}, map[string][]string{
			"web-02.example.internal": {"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", "root@web-02.example.internal", "id"},
		}},
		{"-q runs ssh in quiet mode", []string{"web-01", "-q", "--", "uname", "-r"}, map[string][]string{
			"web-01.example.internal": {"-q", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", "web-01.example.internal", "uname", "-r"},
		}},
		{"a -q after the --, in the Remote command, is not hh's", []string{"web-01", "--", "uname", "-q"}, map[string][]string{
			"web-01.example.internal": {"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", "web-01.example.internal", "uname", "-q"},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, bin, _ := execEnv(t, "")
			// hh's own stdin holds something, so a child that inherited it would read it.
			r := e.runSSHStdin(bin, "typed at hh\n", nil, append([]string{"exec"}, c.args...)...)
			if r.code != 0 {
				t.Fatalf("got %+v", r)
			}
			var wantRuns []string
			for target := range c.want {
				wantRuns = append(wantRuns, target)
			}
			slices.Sort(wantRuns)
			if got := e.sshRuns(); !slices.Equal(got, wantRuns) {
				t.Fatalf("ssh ran for %q, want %q", got, wantRuns)
			}
			for target, want := range c.want {
				if got := e.sshArgv(target); !slices.Equal(got, want) {
					t.Errorf("%s: argv %q, want %q", target, got, want)
				}
				if got := e.sshStdin(target); got != "" {
					t.Errorf("%s: stdin held %q, want it empty and at EOF", target, got)
				}
			}
		})
	}
}

// hostLines are the lines of out that carry a Host's label, in order. hh's own
// lines (the summary) have none.
func hostLines(out string) []string {
	var got []string
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "[") {
			got = append(got, l)
		}
	}
	return got
}

// Line mode: each line a Host prints gets the Host's label, on the stream it
// came from, so `hh exec ... | grep` sees only what the Remote command wrote to stdout.
func TestExecLineModeLabelsEachLineOnItsOwnStream(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "Linux 6.1\n\nsecond line\n", stderr: "warning: one\nwarning: two\n"})
	e.scriptSSH("web-02.example.internal", sshScript{stdout: "Linux 6.2\n"})
	r := e.runSSH(bin, nil, "exec", "web-0", "--", "uname", "-r")
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	got := hostLines(r.stdout)
	slices.Sort(got)
	want := []string{
		"[web-01.example.internal] ",
		"[web-01.example.internal] Linux 6.1",
		"[web-01.example.internal] second line",
		"[web-02.example.internal] Linux 6.2",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("stdout lines:\n%q\nwant:\n%q", got, want)
	}
	// A Host's lines keep the order it printed them in.
	first, second := strings.Index(r.stdout, "Linux 6.1"), strings.Index(r.stdout, "second line")
	if first < 0 || second < first {
		t.Errorf("web-01's lines are missing or out of order:\n%s", r.stdout)
	}
	if got, want := hostLines(r.stderr), []string{"[web-01.example.internal] warning: one", "[web-01.example.internal] warning: two"}; !slices.Equal(got, want) {
		t.Errorf("stderr lines:\n%q\nwant:\n%q", got, want)
	}
	notContains(t, r.stdout, "warning")
	notContains(t, r.stderr, "Linux")
	notContains(t, r.stderr, "second line")
}

// A last line without a newline is still a line.
func TestExecLineModeDeliversALastLineWithoutANewline(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "first\nlast stdout", stderr: "last stderr"})
	r := e.runSSH(bin, nil, "exec", "web-01", "--", "true")
	if want := "[web-01.example.internal] first\n[web-01.example.internal] last stdout\n"; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if got, want := hostLines(r.stderr), []string{"[web-01.example.internal] last stderr"}; !slices.Equal(got, want) {
		t.Errorf("stderr lines = %q, want %q", got, want)
	}
}

// bigLines is n lines of width bytes each, every one different, and filler is
// the byte that fills the rest of each line: a line that mixed with another
// Host's would not be any of them.
func bigLines(n, width int, filler byte) []string {
	out := make([]string, n)
	for i := range out {
		head := "L" + strconv.Itoa(i) + "-"
		out[i] = head + strings.Repeat(string(filler), width-len(head))
	}
	return out
}

// Nothing is truncated: 200 lines of 5,000 characters all arrive, whole.
func TestExecLineModeLosesNothingOnLongLines(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	want := bigLines(200, 5000, 'x')
	e.scriptSSH("web-01.example.internal", sshScript{stdout: strings.Join(want, "\n") + "\n"})
	r := e.runSSH(bin, nil, "exec", "web-01", "--", "cat", "big")
	got := hostLines(r.stdout)
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for i, l := range got {
		if l != "[web-01.example.internal] "+want[i] {
			t.Fatalf("line %d is %d bytes and differs from what the Host printed", i, len(l))
		}
	}
}

// fleetEnv is execEnv over n Hosts, web-01 to web-<n>.example.internal.
func fleetEnv(t *testing.T, n int) (e *env, binDir string, targets []string) {
	t.Helper()
	var inv strings.Builder
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("web-%02d.example.internal", i)
		targets = append(targets, name)
		fmt.Fprintf(&inv, "%s ansible_host=192.0.2.%d\n", name, i)
	}
	e = newEnv(t)
	e.writeConfig("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + e.writeFile("inv.ini", inv.String()) + "\"]\n" + invT())
	binDir, _ = e.fakeSSH()
	e.perTargetSSH()
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e, binDir, targets
}

// Twenty Hosts print long lines on both streams at the same moment (the fakes
// wait for each other, so none starts printing before all are running). Every
// line that reaches hh's stdout or stderr is one whole line of one Host. Two
// things keep them whole: the runner never overlaps OnLine calls, and printLine
// writes a line with one Write. Either alone keeps this passing (on macOS even
// a long Write to a pipe is not mixed with another's), so it fails only when
// both are gone; internal/runner's TestOnLineCallsNeverOverlap pins the
// runner's half, and internal/cli's TestPrintLineWritesLabelTextAndNewlineWithOneWrite
// the other.
func TestExecLineModeNeverMixesLinesFromConcurrentHosts(t *testing.T) {
	t.Parallel()
	const hosts, perStream, width = 20, 30, 5000
	e, bin, targets := fleetEnv(t, hosts)
	want := map[string]bool{}
	for i, target := range targets {
		filler := byte('a' + i)
		out, errLines := bigLines(perStream, width, filler), bigLines(perStream, width, filler-32)
		e.scriptSSH(target, sshScript{stdout: strings.Join(out, "\n") + "\n", stderr: strings.Join(errLines, "\n") + "\n"})
		for _, l := range append(out, errLines...) {
			want["["+target+"] "+l] = true
		}
	}
	r := e.runSSH(bin, []string{"FAKE_SSH_BARRIER=" + strconv.Itoa(hosts)}, "exec", "web", "--", "cat", "big")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %d bytes", r.code, len(r.stderr))
	}
	for name, out := range map[string]string{"stdout": r.stdout, "stderr": r.stderr} {
		got := hostLines(out)
		if len(got) != hosts*perStream {
			t.Errorf("%s has %d lines, want %d", name, len(got), hosts*perStream)
		}
		seen := map[string]bool{}
		for _, l := range got {
			if !want[l] {
				t.Fatalf("%s has a line that is no Host's line (%d bytes, starts %.60q)", name, len(l), l)
			}
			seen[l] = true
		}
		if len(seen) != hosts*perStream {
			t.Errorf("%s has %d different lines, want %d", name, len(seen), hosts*perStream)
		}
	}
}

// Every Host succeeds: exit 0, one summary line on stderr, nothing about failures.
func TestExecSummaryWhenEveryHostSucceeds(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "ok\n"})
	r := e.runSSH(bin, nil, "exec", "web", "--", "uname", "-r")
	if r.code != 0 || r.stdout != "[web-01.example.internal] ok\n" || r.stderr != "hh: 3 Hosts, 3 succeeded\n" {
		t.Errorf("got %+v", r)
	}
	one := e.runSSH(bin, nil, "exec", "web-02", "--", "uname", "-r")
	if one.code != 0 || one.stderr != "hh: 1 Host, 1 succeeded\n" {
		t.Errorf("for one Host got %+v", one)
	}
}

// ssh exits 255 for its own failures and the Remote command can also exit 255;
// the two cannot be told apart, so 255 is unreachable. Every other non-zero
// status is the Remote command's. What the failing Hosts printed is still printed.
func TestExecSummaryNamesEachHostThatDidNotSucceed(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("web-01.example.internal", sshScript{stdout: "partial\n", stderr: "boom\n", exit: 2})
	// UNVERIFIED: guessed shape; this stderr text is hand-written, not a recording of ssh.
	e.scriptSSH("web-02.example.internal", sshScript{stderr: "ssh: connect to host web-02.example.internal port 22: Connection refused\n", exit: 255})
	e.scriptSSH("web-03.example.internal", sshScript{stdout: "fine\n"})
	r := e.runSSH(bin, nil, "exec", "web", "--retries", "0", "--", "uname", "-r")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	wantSummary := "hh: 3 Hosts, 1 succeeded\n" +
		"web-01.example.internal: exited 2\n" +
		"web-02.example.internal: unreachable\n"
	if !strings.HasSuffix(r.stderr, wantSummary) {
		t.Errorf("stderr does not end with the summary:\n%s", r.stderr)
	}
	contains(t, r.stdout, "[web-03.example.internal] fine\n")
	contains(t, r.stdout, "[web-01.example.internal] partial\n")
	contains(t, r.stderr, "[web-01.example.internal] boom\n")
	contains(t, r.stderr, "[web-02.example.internal] ssh: connect to host")
}

// A Host with no Address is an unreachable Result and does not stop the others.
func TestExecHostWithNoAddressIsUnreachableAndTheOthersRun(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	e.scriptSSH("192.0.2.11", sshScript{stdout: "eleven\n"})
	e.scriptSSH("192.0.2.12", sshScript{stdout: "twelve\n"})
	r := e.runSSH(bin, nil, "exec", "web", "--addr", "external", "--", "uname", "-r")
	if r.code != 6 {
		t.Errorf("exit = %d, want 6", r.code)
	}
	if got, want := e.sshRuns(), []string{"192.0.2.11", "192.0.2.12"}; !slices.Equal(got, want) {
		t.Errorf("ssh ran for %q, want %q", got, want)
	}
	contains(t, r.stdout, "[web-01.example.internal] eleven\n")
	contains(t, r.stdout, "[web-02.example.internal] twelve\n")
	contains(t, r.stderr, "hh: 3 Hosts, 2 succeeded\n")
	contains(t, r.stderr, "web-03.example.internal: unreachable: ")
	contains(t, r.stderr, "no external address")
}

func TestExecNothingMatchedStartsNoProcess(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "nonesuch", "--", "uname")
	if r.code != 3 || r.stdout != "" {
		t.Fatalf("got %+v", r)
	}
	contains(t, r.stderr, "no match")
	notContains(t, r.stderr, "succeeded")
	if runs := e.sshRuns(); len(runs) != 0 {
		t.Errorf("ssh ran for %v", runs)
	}
	sshNotRun(t, argv)
}

// peakOf runs hh and returns the most runs of the fake ssh that any run saw in
// flight at its start.
func (e *env) peakOf(t *testing.T, bin string, extraEnv []string, args ...string) (peak int, r result) {
	t.Helper()
	r = e.runSSH(bin, extraEnv, args...)
	return e.sshPeak(), r
}

// -m N is the most Hosts running at once. The count comes from the fake ssh's
// in-flight counter, not from how long anything took.
func TestExecMaxJobsBoundsHowManyHostsRunAtOnce(t *testing.T) {
	t.Parallel()
	t.Run("-m 1 runs the Hosts one at a time", func(t *testing.T) {
		t.Parallel()
		e, bin, _ := execEnv(t, "")
		peak, r := e.peakOf(t, bin, []string{"FAKE_SSH_DELAY=0.3"}, "exec", "example", "-m", "1", "--", "true")
		if r.code != 0 {
			t.Fatalf("got %+v", r)
		}
		if runs := e.sshRuns(); len(runs) != 4 {
			t.Errorf("ssh ran for %q, want all 4 Hosts", runs)
		}
		if peak != 1 {
			t.Errorf("peak in flight = %d, want 1", peak)
		}
	})
	t.Run("--max-jobs 3 never runs more than three", func(t *testing.T) {
		t.Parallel()
		e, bin, targets := fleetEnv(t, 8)
		// Hold each run until three are in flight, so the peak reaches the limit
		// however slowly the machine starts processes.
		peak, r := e.peakOf(t, bin, []string{"FAKE_SSH_DELAY=0.3", "FAKE_SSH_BARRIER=3"}, "exec", "web", "--max-jobs", "3", "--", "true")
		if r.code != 0 {
			t.Fatalf("got %+v", r)
		}
		if runs := e.sshRuns(); !slices.Equal(runs, targets) {
			t.Errorf("ssh ran for %q, want all of %q", runs, targets)
		}
		if peak != 3 {
			t.Errorf("peak in flight = %d, want 3", peak)
		}
	})
	t.Run("the default is 100", func(t *testing.T) {
		t.Parallel()
		e, bin, targets := fleetEnv(t, 120)
		peak, r := e.peakOf(t, bin, []string{"FAKE_SSH_DELAY=0.5", "FAKE_SSH_BARRIER=100"}, "exec", "web", "--", "true")
		if r.code != 0 {
			t.Fatalf("got %+v", r)
		}
		// Three-digit names sort differently from two-digit ones, so sort the targets.
		if runs := e.sshRuns(); !slices.Equal(runs, slices.Sorted(slices.Values(targets))) {
			t.Errorf("ssh ran for %d Hosts, want %d", len(runs), len(targets))
		}
		if peak != 100 {
			t.Errorf("peak in flight = %d, want 100", peak)
		}
	})
}

// sshRunOrder is the target of every run of the fake ssh, in the order the runs
// started (sshRuns sorts them). Only a run with -m 1 has an order that means
// anything.
func (e *env) sshRunOrder() []string {
	b, _ := os.ReadFile(filepath.Join(e.fakeDir(), "runs.log"))
	return lines(string(b))
}
