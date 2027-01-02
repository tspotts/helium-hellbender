package connect

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

// scratchSSH writes an ssh config under t.TempDir and returns a ProbeFunc that
// runs the real `ssh -G -F <config>`. The suite is skipped when ssh is absent.
func scratchSSH(t *testing.T, config string) ProbeFunc {
	t.Helper()
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("ssh not installed")
	}
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return func(argv []string) ([]byte, error) {
		return RunSSH(append([]string{argv[0], argv[1], "-F", cfg}, argv[2:]...))
	}
}

func probedHost() model.Host {
	return model.Host{
		Name:      "web",
		Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.1"}},
		// The inventory's ansible_user and ansible_port are Attributes only;
		// Connect leaves user and port to ssh config.
		Sources: []model.Provenance{{
			Source: "inv", SourceType: "inventory",
			Rows: modeltest.AttrRows(map[string]model.Values{"ansible_user": {"inventoryuser"}, "ansible_port": {"2200"}}),
		}},
	}
}

func argv(t *testing.T, h model.Host, o Options) string {
	t.Helper()
	c, err := Resolve(h, o)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(c.Argv(), " ")
}

func TestProbeNameSpecificBlockPassesName(t *testing.T) {
	probe := scratchSSH(t, "Host web\n  User alice\n  Port 2222\n")
	if got := argv(t, probedHost(), Options{Probe: probe}); got != "ssh web" {
		t.Errorf("got %q", got)
	}
}

func TestProbeFailureStopsResolveWithSSHMessage(t *testing.T) {
	probe := func([]string) ([]byte, error) {
		return nil, errors.New("/x/config line 3: Bad configuration option: bogus")
	}
	_, err := Resolve(probedHost(), Options{Probe: probe})
	if err == nil || !strings.Contains(err.Error(), "Bad configuration option: bogus") {
		t.Errorf("err = %v", err)
	}
}

func TestProbeBrokenRealConfigReportsSSHMessage(t *testing.T) {
	probe := scratchSSH(t, "Host web\n  Bogus yes\n")
	_, err := Resolve(probedHost(), Options{Probe: probe})
	if err == nil || !strings.Contains(err.Error(), "Bad configuration option") {
		t.Errorf("err = %v", err)
	}
}

func TestNilProbeSkipsProbing(t *testing.T) {
	if got := argv(t, probedHost(), Options{}); got != "ssh 10.0.0.1" {
		t.Errorf("got %q", got)
	}
}

func TestExplicitAddrSkipsProbingExceptName(t *testing.T) {
	calls := 0
	probe := func([]string) ([]byte, error) { calls++; return nil, errors.New("boom") }
	for _, addr := range []string{"192.0.2.9", "internal"} {
		if _, err := Resolve(probedHost(), Options{Addr: addr, Probe: probe}); err != nil {
			t.Errorf("--addr %s: %v", addr, err)
		}
	}
	if calls != 0 {
		t.Errorf("probe ran %d times", calls)
	}
	// --addr name still passes the name to a matching block.
	cfg := scratchSSH(t, "Host web\n  User alice\n  Port 2222\n")
	if got := argv(t, probedHost(), Options{Addr: "name", Probe: cfg}); got != "ssh web" {
		t.Errorf("--addr name: %q", got)
	}
}

func TestProbeSSHConfigMatrix(t *testing.T) {
	dir := t.TempDir()
	inc := filepath.Join(dir, "included")
	if err := os.WriteFile(inc, []byte("Host web\n  User fromincl\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		config string
		opts   Options
		host   func(model.Host) model.Host
		want   string
	}{
		{"no block for the name uses the address",
			"Host other\n  User x\n", Options{}, nil, "ssh 10.0.0.1"},
		{"Host * alone is not name-specific",
			"Host *\n  User globaluser\n  Port 2022\n", Options{}, nil, "ssh 10.0.0.1"},
		{"block without User/Port passes the name",
			"Host web\n  ProxyJump bastion\n", Options{}, nil, "ssh web"},
		{"HostName entry counts as a match",
			"Host web\n  HostName 192.0.2.7\n", Options{}, nil, "ssh web"},
		{"only Port set",
			"Host web\n  Port 2222\n", Options{}, nil, "ssh web"},
		{"only User set",
			"Host web\n  User alice\n", Options{}, nil, "ssh web"},
		{"Include is followed",
			"Include " + inc + "\n", Options{}, nil, "ssh web"},
		{"Match host block",
			"Match host web\n  User viamatch\n", Options{}, nil, "ssh web"},
		{"Match user is evaluated without user@: no match",
			"Match host web user alice\n  Port 3333\n", Options{}, nil, "ssh 10.0.0.1"},
		{"Match user is evaluated with the user@ Connect will use",
			"Match host web user alice\n  Port 3333\n", Options{QueryUser: "alice"}, nil, "ssh alice@web"},
		{"Match user sees -l from passthrough",
			"Match host web user carol\n  Port 3333\n", Options{Passthrough: []string{"-l", "carol"}}, nil, "ssh web -l carol"},
		{"user@ beats a later -l, so Match user follows user@",
			"Match host web user dave\n  Port 3333\n", Options{QueryUser: "dave", Passthrough: []string{"-l", "carol"}}, nil, "ssh dave@web -l carol"},
		{"user@ beats a later -l, so Match user carol does not match",
			"Match host web user carol\n  Port 3333\n", Options{QueryUser: "dave", Passthrough: []string{"-l", "carol"}}, nil, "ssh dave@10.0.0.1 -l carol"},
		{"alias with a block is passed instead of the name",
			"Host w\n  User viaalias\n", Options{}, func(h model.Host) model.Host { h.Aliases = []string{"w"}; return h }, "ssh w"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := probedHost()
			if c.host != nil {
				h = c.host(h)
			}
			c.opts.Probe = scratchSSH(t, c.config)
			if got := argv(t, h, c.opts); got != c.want {
				t.Errorf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestProbeArgv(t *testing.T) {
	cases := []struct {
		name        string
		queryUser   string
		passthrough []string
		want        []string
	}{
		{"bare name ends options with --", "", nil,
			[]string{"ssh", "-G", "--", "web"}},
		{"user@ prefixes the target", "alice", nil,
			[]string{"ssh", "-G", "--", "alice@web"}},
		{"passthrough follows the target and drops --", "", []string{"-J", "bastion"},
			[]string{"ssh", "-G", "web", "-J", "bastion"}},
		{"user@ and passthrough together", "alice", []string{"-l", "carol", "-p", "2200"},
			[]string{"ssh", "-G", "alice@web", "-l", "carol", "-p", "2200"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := probeArgv("web", c.queryUser, c.passthrough)
			if strings.Join(got, "\x00") != strings.Join(c.want, "\x00") {
				t.Errorf("got %q want %q", got, c.want)
			}
		})
	}
}

func countingProbe(p ProbeFunc, n *int) ProbeFunc {
	return func(argv []string) ([]byte, error) { *n++; return p(argv) }
}

func TestAddrLiteralIPAndKindsSkipProbe(t *testing.T) {
	probe := scratchSSH(t, "Host web\n  User alice\n")
	for _, addr := range []string{"10.0.0.1", "internal"} {
		n := 0
		got := argv(t, probedHost(), Options{Addr: addr, Probe: countingProbe(probe, &n)})
		if n != 0 {
			t.Errorf("--addr %s probed %d times", addr, n)
		}
		if got != "ssh 10.0.0.1" {
			t.Errorf("--addr %s: %q", addr, got)
		}
	}
}

func TestAddrNameStillProbesAndTargetsDisplayNameWhenNoAliasMatches(t *testing.T) {
	probe := scratchSSH(t, "Host unrelated\n  User alice\n")
	h := probedHost()
	h.Aliases = []string{"web-alias"}
	n := 0
	got := argv(t, h, Options{Addr: "name", Probe: countingProbe(probe, &n)})
	if n == 0 {
		t.Error("--addr name must probe")
	}
	if got != "ssh web" {
		t.Errorf("got %q", got)
	}
}

func TestAddrNameTargetsMatchedAliasWhenProbeMatchesAlias(t *testing.T) {
	probe := scratchSSH(t, "Host web-alias\n  User alice\n")
	h := probedHost()
	h.Aliases = []string{"web-alias"}
	got := argv(t, h, Options{Addr: "name", Probe: probe})
	if got != "ssh web-alias" {
		t.Errorf("got %q", got)
	}
}

// A probe that does not end is stopped, and says so: a `Match exec` command that
// hangs must not hold up the Hosts that are waiting to be resolved.
func TestRunSSHStopsAProbeThatDoesNotEnd(t *testing.T) {
	bin := t.TempDir()
	// UNVERIFIED: hand-written fake, not a recording of ssh. It never ends.
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	old := probeTimeout
	probeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { probeTimeout = old })

	start := time.Now()
	_, err := RunSSH([]string{"ssh", "-G", "--", "web"})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("err = %v, want it to say the probe timed out", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("the probe took %v to be stopped", d)
	}
}

// A probe that times out is run once more: under load, `step ssh check-host`
// stalls past the limit for a moment, and the Host must not fail for it. Any
// other failure is final.
func TestRetryOnTimeout(t *testing.T) {
	other := errors.New("Permission denied")
	for _, tt := range []struct {
		name  string
		errs  []error // what each run returns; nil is success
		calls int
		want  error
	}{
		{"succeeds at once", []error{nil}, 1, nil},
		{"a timeout, then success", []error{&probeTimeoutError{time.Second}, nil}, 2, nil},
		{"two timeouts are final", []error{&probeTimeoutError{time.Second}, &probeTimeoutError{2 * time.Second}}, 2, &probeTimeoutError{2 * time.Second}},
		{"another failure is not run again", []error{other}, 1, other},
		{"a stop is not run again", []error{errProbeStopped}, 1, errProbeStopped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			out, err := retryOnTimeout(func() ([]byte, error) {
				e := tt.errs[calls]
				calls++
				if e != nil {
					return nil, e
				}
				return []byte("ok"), nil
			})
			if calls != tt.calls {
				t.Errorf("ran %d times, want %d", calls, tt.calls)
			}
			switch {
			case tt.want == nil && (err != nil || string(out) != "ok"):
				t.Errorf("got %q, %v; want ok", out, err)
			case tt.want != nil && (err == nil || err.Error() != tt.want.Error()):
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// A Host * block whose values mention the host (ControlPath ...%h...) makes
// `ssh -G` print a different value for each name, but it is no block of this
// Host's own: the probe must not call it a match, or --addr and
// address_preference are ignored for everyone.
func TestProbeIgnoresAValueThatOnlyMentionsTheName(t *testing.T) {
	probe := scratchSSH(t, "Host *\n  ControlPath ~/.ssh/cm-%r@%h:%p\n  IdentityFile ~/.ssh/id_%h\n")
	m, err := probeSSHConfig(probe, nil, "web", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.matched {
		t.Error("a Host * block that only uses %h was taken for a block of this Host's own")
	}
	probe = scratchSSH(t, "Host web\n  Port 2200\nHost *\n  ControlPath ~/.ssh/cm-%r@%h:%p\n")
	if m, err = probeSSHConfig(probe, nil, "web", "", nil); err != nil || !m.matched {
		t.Errorf("a block for web is no longer found: %v %v", m, err)
	}
}

// A probe that is stopped takes what ssh started with it (a Match exec command
// is a child of ssh), not just ssh.
func TestRunSSHUntilStopsTheChildrenOfAProbe(t *testing.T) {
	bin, pidFile := t.TempDir(), filepath.Join(t.TempDir(), "child.pid")
	// UNVERIFIED: hand-written fake, not a recording of ssh. It starts a child, as
	// ssh does for a Match exec command, and waits for it.
	script := "#!/bin/sh\nsleep 30 &\necho $! > '" + pidFile + "'\nwait\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	stop := make(chan struct{})
	go func() {
		// Stop it once the fake has started its child.
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if b, err := os.ReadFile(pidFile); err == nil && strings.HasSuffix(string(b), "\n") {
				break
			}
		}
		close(stop)
	}()
	if _, err := RunSSHUntil(stop, []string{"ssh", "-G", "--", "web"}); err == nil {
		t.Fatal("a stopped probe returned no error")
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	// A pid that did not parse is 0, and kill(0, ...) is the caller's own group.
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		t.Fatalf("the fake ssh did not record its child's pid: %q, %v", b, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for syscall.Kill(pid, 0) == nil && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Error("the probe's child is still running after the probe was stopped")
	}
}

// The name is masked in the values only, and a value both probes share is
// compared as it is: a Host named like a keyword (port, user) or like a literal
// value of a Host * block (User web, for Host web) is not a block of its own.
func TestProbeIgnoresAHostNamedLikeAKeywordOrASharedValue(t *testing.T) {
	for _, c := range []struct{ host, config string }{
		{"port", "Host *\n  User alice\n"},
		{"user", "Host *\n  User bob\n"},
		{"web", "Host *\n  User web\n"},
		{"web", "Host *\n  IdentityFile /keys/web.pem\n  IdentityFile ~/.ssh/id_%h\n"},
	} {
		m, err := probeSSHConfig(scratchSSH(t, c.config), nil, c.host, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if m.matched {
			t.Errorf("Host %q with %q was taken for a block of its own", c.host, c.config)
		}
	}
	// A block of the Host's own is still found.
	m, err := probeSSHConfig(scratchSSH(t, "Host port\n  User alice\n"), nil, "port", "", nil)
	if err != nil || !m.matched {
		t.Errorf("a block for port is not found: %v %v", m, err)
	}
}

// A run probes the unmatched name once, not once per name: N Hosts with one
// alias each cost 2N probes of names and one of the unmatched name, not 4N.
func TestBaselineIsProbedOncePerRun(t *testing.T) {
	var n atomic.Int32
	probe := func(argv []string) ([]byte, error) {
		n.Add(1)
		target := argv[len(argv)-1]
		return []byte("host " + target + "\nhostname " + target + "\nuser me\n"), nil
	}
	const hosts = 5
	o := Options{Probe: probe, Baseline: NewBaseline()}
	var wg sync.WaitGroup
	for i := range hosts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h := model.Host{Name: fmt.Sprintf("web%d", i), Aliases: []string{fmt.Sprintf("alias%d", i)}}
			if _, err := Resolve(h, o); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got, want := int(n.Load()), 2*hosts+1; got != want {
		t.Errorf("%d Hosts made %d probes, want %d", hosts, got, want)
	}
}

// A baseline probe that fails is not kept: the next Host probes again, so a
// timeout under load does not make every later Host unreachable.
func TestBaselineRetriesAfterAFailure(t *testing.T) {
	var baselines atomic.Int32
	probe := func(argv []string) ([]byte, error) {
		target := argv[len(argv)-1]
		if strings.HasPrefix(target, "hhprobe") && baselines.Add(1) == 1 {
			return nil, errors.New("timed out")
		}
		return []byte("host " + target + "\nhostname " + target + "\nuser me\n"), nil
	}
	o := Options{Probe: probe, Baseline: NewBaseline()}
	if _, err := Resolve(model.Host{Name: "web1", Aliases: []string{"a1"}}, o); err == nil {
		t.Fatal("the first Host resolved although its baseline probe failed")
	}
	if _, err := Resolve(model.Host{Name: "web2", Aliases: []string{"a2"}}, o); err != nil {
		t.Errorf("a later Host inherited the failed baseline: %v", err)
	}
}
