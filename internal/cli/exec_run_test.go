package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These tests run exec in the test process, with a fake ssh on PATH that records
// its argv. The rest of exec is tested through the binary in e2e/exec_test.go.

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

// execRunEnv syncs the inventory inv and puts a fake ssh first on PATH. It
// returns a func that gives the argv of every run of the fake ssh as one line
// each, sorted, each word in brackets (see sshArgv).
//
// The ssh config probe is off so the fake runs only for an Exec.
func execRunEnv(t *testing.T, inv string) (runs func() []string) {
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
	// The ssh config an Exec reads: one with a block for a name, so that the
	// probe runs unless a test says otherwise (see useSSHConfig).
	useSSHConfig(t, "Host web-01\n  User a\n")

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
	words := append([]string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "RequestTTY=no", "-o", "RemoteCommand=none", "--", target}, remote...)
	return "[" + strings.Join(words, "][") + "]"
}

// The Remote command's words reach ssh as they were given, one argument each,
// and it runs on every Host with nothing said before the summary.
func TestExecRunsTheRemoteCommandOnEveryHost(t *testing.T) {
	runs := execRunEnv(t, execInv)
	code, out, errs := connectWith("exec", "web", "--", "sh", "-c", "ps | wc -l")
	if code != 0 || out != "" || errs != "hh: 3 Hosts, 3 succeeded\n" {
		t.Errorf("%d %q %q", code, out, errs)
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

// A Host that cannot be resolved is counted and named in the summary like the
// others; it has no ssh to run, and is an unreachable Result.
func TestExecCountsAHostWithNoAddress(t *testing.T) {
	runs := execRunEnv(t, execInv)
	code, _, errs := connectWith("exec", "web", "--addr", "external", "--", "uname", "-r")
	if code != ExitExecFailed {
		t.Errorf("exit = %d, want %d", code, ExitExecFailed)
	}
	for _, want := range []string{"hh: 3 Hosts, 2 succeeded\n", "web-03.example.internal: unreachable: "} {
		if !strings.Contains(errs, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errs)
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

// Resolving a Host can run `ssh -G` (a probe for its name and for each alias),
// so doing it one Host after another leaves hh silent for as long as all the
// probes take. Hosts are resolved several at a time. The fake probe returns only once three
// probes are in flight at once, or after 300 ms (goroutines, not processes, so
// that is long): with one Host at a time the peak stays at one.
func TestExecResolvesSeveralHostsAtOnce(t *testing.T) {
	runs := execRunEnv(t, fleetInv(6))
	var mu sync.Mutex
	var inflight, peak int
	reached := make(chan struct{})
	var once sync.Once
	old := probeSSHUntil
	probeSSHUntil = func(_ <-chan struct{}, argv []string) ([]byte, error) {
		mu.Lock()
		inflight++
		peak = max(peak, inflight)
		if inflight >= 3 {
			once.Do(func() { close(reached) })
		}
		mu.Unlock()
		defer func() {
			mu.Lock()
			inflight--
			mu.Unlock()
		}()
		select {
		case <-reached:
		case <-time.After(300 * time.Millisecond):
		}
		// UNVERIFIED: guessed shape (a short `ssh -G` output), as in fakeProbe.
		return []byte("hostname " + argv[len(argv)-1] + "\n"), nil
	}
	t.Cleanup(func() { probeSSHUntil = old })

	code, _, errs := connectWith("--probe-ssh-config", "exec", "--retries", "0", "web", "--", "uptime")
	if code != 0 || errs != "hh: 6 Hosts, 6 succeeded\n" {
		t.Errorf("%d %q", code, errs)
	}
	if peak < 3 {
		t.Errorf("at most %d probes were in flight at once, want Hosts resolved several at a time", peak)
	}
	if got := runs(); len(got) != 6 {
		t.Errorf("ssh ran %d times, want 6: %q", len(got), got)
	}
}

// peakProbes runs an Exec of n Hosts with the extra arguments before the
// `--`, and returns the most `ssh -G` probes that were in flight at once. The
// fake probe returns only once want probes are in flight, or after 2 s.
func peakProbes(t *testing.T, n, want int, extra ...string) int {
	t.Helper()
	runs := execRunEnv(t, fleetInv(n))
	var mu sync.Mutex
	var inflight, peak int
	reached := make(chan struct{})
	var once sync.Once
	old := probeSSHUntil
	probeSSHUntil = func(_ <-chan struct{}, argv []string) ([]byte, error) {
		mu.Lock()
		inflight++
		peak = max(peak, inflight)
		if inflight >= want {
			once.Do(func() { close(reached) })
		}
		mu.Unlock()
		defer func() {
			mu.Lock()
			inflight--
			mu.Unlock()
		}()
		select {
		case <-reached:
		case <-time.After(2 * time.Second):
		}
		return []byte("hostname " + argv[len(argv)-1] + "\n"), nil
	}
	t.Cleanup(func() { probeSSHUntil = old })

	args := append([]string{"--probe-ssh-config", "exec", "web"}, extra...)
	code, _, errs := connectWith(append(args, "--", "uptime")...)
	if want := fmt.Sprintf("hh: %d Hosts, %d succeeded\n", n, n); code != 0 || errs != want {
		t.Errorf("%d %q, want 0 %q", code, errs, want)
	}
	if got := runs(); len(got) != n {
		t.Errorf("ssh ran %d times, want %d", len(got), n)
	}
	return peak
}

// -m is how many Hosts run at once, and a Host holds its slot while it is
// resolved, so -m is also how many may be resolved at once: a lower limit
// (it was 16) keeps the slots empty while probes that each take a fraction of
// a second queue up behind it.
func TestExecResolvesAsManyHostsAtOnceAsMSays(t *testing.T) {
	if peak := peakProbes(t, 40, 40, "-m", "40"); peak < 40 {
		t.Errorf("at most %d probes were in flight at once with -m 40, want 40", peak)
	}
}

// Without -m, 100 Hosts run at once (it was 50). A real fleet of 1,662 Hosts
// ran in 50 s at 100, and in 73 s at 50; more than 100 did not help.
func TestExecRunsAHundredHostsAtOnceByDefault(t *testing.T) {
	if peak := peakProbes(t, 120, 100); peak != 100 {
		t.Errorf("%d probes were in flight at once by default, want 100", peak)
	}
}

// A Host's ssh starts as soon as that Host is resolved, not when every Host is:
// the probes of web-02 and web-03 wait for web-01's ssh to have run (or fail
// after 3 s), so an Exec that resolves them all before it starts any fails them.
func TestExecStartsAHostBeforeTheOthersAreResolved(t *testing.T) {
	runs := execRunEnv(t, fleetInv(3))
	old := probeSSHUntil
	probeSSHUntil = func(_ <-chan struct{}, argv []string) ([]byte, error) {
		target := argv[len(argv)-1]
		first := strings.Contains(target, "web-01") || strings.Contains(target, "192.0.2.1") && !strings.Contains(target, "192.0.2.12") && !strings.Contains(target, "192.0.2.13") || strings.HasPrefix(target, "hhprobe")
		if !first {
			for deadline := time.Now().Add(3 * time.Second); len(runs()) == 0; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					return nil, fmt.Errorf("resolved %s before any Host had started", target)
				}
			}
		}
		// UNVERIFIED: guessed shape (a short `ssh -G` output), as in fakeProbe.
		return []byte("hostname " + target + "\n"), nil
	}
	t.Cleanup(func() { probeSSHUntil = old })

	code, _, errs := connectWith("--probe-ssh-config", "exec", "--retries", "0", "web", "--", "uptime")
	if code != 0 || errs != "hh: 3 Hosts, 3 succeeded\n" {
		t.Errorf("%d %q", code, errs)
	}
}

// An empty Query matches every cached Host, and a blank Remote command reaches
// ssh as no command at all. `hh exec "$query" -- reboot` with $query unset must
// not run reboot on the fleet, so both are usage errors, before anything is
// searched or run.
func TestExecRejectsABlankQueryOrRemoteCommand(t *testing.T) {
	for _, args := range [][]string{
		{"exec", "", "--", "reboot"},
		{"exec", " ", "\t", "--", "reboot"},
		{"exec", "web", "--", ""},
		{"exec", "web", "--", " ", "\t"},
	} {
		runs := execRunEnv(t, execInv)
		code, out, errs := connectWith(args...)
		if code != ExitUsage || out != "" || !strings.Contains(errs, "blank") {
			t.Errorf("%q: %d %q %q, want a usage error that says blank", args, code, out, errs)
		}
		if got := runs(); got != nil {
			t.Errorf("%q: ssh ran: %q", args, got)
		}
	}
}

// The ssh config probe is given this run's -o options, as Connect gives it its
// passthrough: with -o User=admin a `Match host web user admin` block applies,
// and a probe made without it would not see the block.
func TestExecProbesWithTheRunsSSHOptions(t *testing.T) {
	execRunEnv(t, execInv)
	var mu sync.Mutex
	var probed [][]string
	old := probeSSHUntil
	probeSSHUntil = func(_ <-chan struct{}, argv []string) ([]byte, error) {
		mu.Lock()
		probed = append(probed, argv)
		mu.Unlock()
		// UNVERIFIED: guessed shape (a short `ssh -G` output), as in fakeProbe.
		return []byte("hostname " + argv[2] + "\n"), nil
	}
	t.Cleanup(func() { probeSSHUntil = old })

	code, _, errs := connectWith("--probe-ssh-config", "exec", "--retries", "0", "web-01", "-o", "User=admin", "--", "uptime")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if len(probed) == 0 {
		t.Fatal("ssh -G was not run")
	}
	for _, argv := range probed {
		if !slices.Equal(argv[len(argv)-2:], []string{"-o", "User=admin"}) {
			t.Errorf("probe ran %q, want it to end with -o User=admin", argv)
		}
	}
}

// A Query whose every Term is incomplete (a field with no value yet, a lone "!")
// parses to no constraint, so it matches every Host: `hh exec name: --
// reboot` would run on the fleet. It is a usage error, before anything is
// searched or run. One complete Term beside an incomplete one still runs.
func TestExecRejectsAQueryThatConstrainsNothing(t *testing.T) {
	for _, query := range [][]string{{"name:"}, {"name="}, {"!"}, {"name:$"}, {"!", "name:"}, {"alice@name:"}} {
		runs := execRunEnv(t, execInv)
		code, out, errs := connectWith(append(append([]string{"exec"}, query...), "--", "reboot")...)
		if code != ExitUsage || out != "" || !strings.Contains(errs, "every Host") {
			t.Errorf("%q: %d %q %q, want a usage error that says the Query matches every Host", query, code, out, errs)
		}
		if got := runs(); got != nil {
			t.Errorf("%q: ssh ran: %q", query, got)
		}
	}
	runs := execRunEnv(t, execInv)
	if code, _, errs := connectWith("exec", "web-01", "name:", "--", "true"); code != 0 {
		t.Errorf("a complete Term beside an incomplete one: %d %q", code, errs)
	}
	if got := runs(); len(got) != 1 {
		t.Errorf("ran %d Hosts, want 1: %q", len(got), got)
	}
}

// A leading "!" is Negation and "key=" or "key:" starts a Filter: neither is a
// user name before an @. `hh exec '!db@web'` must not connect as "!db", and an
// email-valued Filter (owner=bob@example.com) must not connect as "owner=bob".
func TestExecDoesNotTakeANegationOrAFilterForAUser(t *testing.T) {
	for _, q := range []string{"!db@web", "name=web-01@example", "name:web-01@example", "!@web"} {
		execRunEnv(t, execInv)
		code, out, errs := connectWith("exec", q, "--dry-run", "--", "id")
		for _, bad := range []string{"!db@", "name=", "name:", "!@"} {
			if strings.Contains(out, bad) {
				t.Errorf("%q: the dry run uses %q as a user:\n%s (%d %q)", q, bad, out, code, errs)
			}
		}
	}
	execRunEnv(t, execInv)
	if _, out, _ := connectWith("exec", "alice@web-01", "--dry-run", "--", "id"); !strings.Contains(out, "alice@web-01.example.internal") {
		t.Errorf("alice@ is still a user: %s", out)
	}
}

// useSSHConfig makes an Exec read one ssh config file with this content, in
// place of the real ~/.ssh/config and /etc/ssh/ssh_config.
func useSSHConfig(t *testing.T, content string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ssh_config")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	old := sshConfigFiles
	sshConfigFiles = func() []string { return []string{p} }
	t.Cleanup(func() { sshConfigFiles = old })
}

// When no block of the ssh config can be specific to a Host's name (Host * and
// nothing else), the probe has nothing to find: an Exec runs no ssh -G, and
// each Host is reached as address_preference says. A config with a block for
// a name (execRunEnv's default) keeps the probe.
func TestExecSkipsTheProbeWhenNoBlockIsSpecificToAName(t *testing.T) {
	runs := execRunEnv(t, execInv)
	useSSHConfig(t, "Host *\n  ServerAliveInterval 30\n")
	var mu sync.Mutex
	probes := 0
	old := probeSSHUntil
	probeSSHUntil = func(_ <-chan struct{}, argv []string) ([]byte, error) {
		mu.Lock()
		probes++
		mu.Unlock()
		// UNVERIFIED: guessed shape (a short `ssh -G` output), as in fakeProbe.
		return []byte("hostname " + argv[len(argv)-1] + "\n"), nil
	}
	t.Cleanup(func() { probeSSHUntil = old })

	code, _, errs := connectWith("--probe-ssh-config", "exec", "--retries", "0", "web", "--", "uptime")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if len(runs()) == 0 {
		t.Fatal("ssh did not run")
	}
	if probes != 0 {
		t.Errorf("%d ssh -G probes, want 0", probes)
	}
}

// countProbes replaces the ssh -G probe with one that counts its runs.
func countProbes(t *testing.T) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	old := probeSSHUntil
	probeSSHUntil = func(_ <-chan struct{}, argv []string) ([]byte, error) {
		n.Add(1)
		// UNVERIFIED: guessed shape (a short `ssh -G` output), as in fakeProbe.
		return []byte("hostname " + argv[len(argv)-1] + "\n"), nil
	}
	t.Cleanup(func() { probeSSHUntil = old })
	return &n
}

// A Host that a `Match host ... exec` line of the ssh config covers is reached
// by name without a probe: the probe would run that command for each Host to
// learn what the line says. --probe gives the run the probe of every name.
func TestExecSkipsTheProbeOfANameAMatchHostLineCovers(t *testing.T) {
	runs := execRunEnv(t, execInv)
	useSSHConfig(t, "Match host *.example.internal exec \"true\"\n  User a\n")
	probes := countProbes(t)

	code, _, errs := connectWith("--probe-ssh-config", "exec", "--retries", "0", "web", "--", "uptime")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if n := probes.Load(); n != 0 {
		t.Errorf("%d ssh -G probes, want 0", n)
	}
	got := runs()
	if len(got) != 3 {
		t.Fatalf("ssh ran %d times, want 3: %q", len(got), got)
	}
	for _, l := range got {
		if !strings.Contains(l, "[web-0") || !strings.Contains(l, ".example.internal]") {
			t.Errorf("run %q is not to the Host's name", l)
		}
	}

	code, _, errs = connectWith("--probe-ssh-config", "exec", "--retries", "0", "--probe", "web", "--", "uptime")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if n := probes.Load(); n == 0 {
		t.Error("--probe made no ssh -G probe")
	}
}

// failingSSH makes the fake ssh exit 255, as it does for a Host it cannot reach.
func failingSSH(t *testing.T) { failingSSHSaying(t, "") }

// failingSSHSaying is failingSSH with a line on stderr, as ssh prints for a
// failure: "Connection refused", "Connection timed out during banner exchange".
func failingSSHSaying(t *testing.T, msg string) {
	t.Helper()
	bin := strings.SplitN(os.Getenv("PATH"), ":", 2)[0]
	script := "#!/bin/sh\n"
	if msg != "" {
		script += "echo '" + msg + "' >&2\n"
	}
	script += "exit 255\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A Host that did not connect because the server or the path was overloaded (it
// timed out during the banner exchange, or the connection was reset) would not
// have connected to its Address either, so --probe is no help and the summary
// does not name it. A refusal or a missing name is a failure that a different
// route could have avoided, so the summary still does.
func TestExecHintsAtProbeOnlyForFailuresARouteCouldHaveAvoided(t *testing.T) {
	cases := []struct {
		msg  string
		hint bool
	}{
		{"", true},
		{"ssh: Could not resolve hostname web-01: nodename nor servname provided", true},
		{"ssh: connect to host web-01 port 22: Connection refused", true},
		{"Connection timed out during banner exchange", false},
		{"Connection closed by remote host", false},
		{"Connection reset by peer", false},
		{"kex_exchange_identification: read: Connection reset by peer", false},
	}
	for _, c := range cases {
		t.Run(c.msg, func(t *testing.T) {
			execRunEnv(t, execInv)
			failingSSHSaying(t, c.msg)
			useSSHConfig(t, "Match host *.example.internal exec \"true\"\n")
			countProbes(t)

			code, _, errs := connectWith("--probe-ssh-config", "exec", "--retries", "0", "web", "--", "uptime")
			if code != ExitExecFailed {
				t.Fatalf("code %d, want %d; %s", code, ExitExecFailed, errs)
			}
			if got := strings.Contains(errs, "run it again with --probe"); got != c.hint {
				t.Errorf("hint to use --probe = %v, want %v:\n%s", got, c.hint, errs)
			}
		})
	}
}

// A Host reached by name without a probe may be one that the probe would have
// sent to its Address (the exec of its Match line fails for it). So when such a
// Host is unreachable the summary says when --probe is the thing to try, and it
// says nothing otherwise.
func TestExecHintsAtProbeWhenAHostReachedByNameIsUnreachable(t *testing.T) {
	execRunEnv(t, execInv)
	failingSSH(t)
	useSSHConfig(t, "Match host *.example.internal exec \"true\"\n")
	countProbes(t)

	code, _, errs := connectWith("--probe-ssh-config", "exec", "--retries", "0", "web", "--", "uptime")
	if code != ExitExecFailed {
		t.Fatalf("code %d, want %d; %s", code, ExitExecFailed, errs)
	}
	if !strings.Contains(errs, "--probe") || !strings.Contains(errs, "3 ") {
		t.Errorf("stderr has no hint that names --probe and the 3 Hosts:\n%s", errs)
	}

	_, _, errs = connectWith("--probe-ssh-config", "exec", "--retries", "0", "--probe", "web", "--", "uptime")
	if strings.Contains(errs, "run it again with --probe") {
		t.Errorf("a run that probed every name still says to use --probe:\n%s", errs)
	}

	useSSHConfig(t, "Host web-01.example.internal\n  User a\n")
	_, _, errs = connectWith("--probe-ssh-config", "exec", "--retries", "0", "web", "--", "uptime")
	if strings.Contains(errs, "--probe") {
		t.Errorf("no Host was reached without a probe, but stderr says --probe:\n%s", errs)
	}
}

// flakySSH makes the fake ssh exit 255 for its first n runs and then succeed.
func flakySSH(t *testing.T, n int) {
	t.Helper()
	bin := strings.SplitN(os.Getenv("PATH"), ":", 2)[0]
	count := filepath.Join(bin, "count")
	_ = os.Remove(count)
	script := "#!/bin/sh\necho x >> '" + count + "'\n" +
		"if [ \"$(wc -l < '" + count + "')\" -le " + strconv.Itoa(n) + " ]; then exit 255; fi\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// An Exec tries a Host up to 3 more times when ssh exits 255 (--retries 3), and
// waits 1s before the first retry (--retry-delay 1s), unless the flags say
// otherwise. --retries 0 is how a command that is unsafe to run twice is kept
// from running again.
func TestExecRetriesByDefault(t *testing.T) {
	if defaultRetries != 3 || defaultRetryDelay != time.Second {
		t.Errorf("defaults are --retries %d and --retry-delay %v, want 3 and 1s", defaultRetries, defaultRetryDelay)
	}

	execRunEnv(t, execInv)
	flakySSH(t, 2)
	code, _, errs := connectWith("exec", "-q", "web-01", "--", "uptime")
	if code != 0 {
		t.Fatalf("a Host that fails twice and then connects: code %d, want 0 (3 attempts by default); %s", code, errs)
	}

	flakySSH(t, 1)
	code, _, errs = connectWith("exec", "-q", "--retries", "0", "web-01", "--", "uptime")
	if code != ExitExecFailed {
		t.Errorf("--retries 0: code %d, want %d; %s", code, ExitExecFailed, errs)
	}
}
