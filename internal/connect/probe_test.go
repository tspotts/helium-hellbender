package connect

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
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
		SSHUser:   "inventoryuser",
		SSHPort:   2200,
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

func TestProbeNameSpecificBlockPassesNameAndDefersUserAndPort(t *testing.T) {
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
	if got := argv(t, probedHost(), Options{}); got != "ssh -p 2200 -l inventoryuser 10.0.0.1" {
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
	// --addr name still defers user/port to a matching block.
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
		{"no block for the name uses the address and inventory user/port",
			"Host other\n  User x\n", Options{}, nil, "ssh -p 2200 -l inventoryuser 10.0.0.1"},
		{"Host * alone is not name-specific",
			"Host *\n  User globaluser\n  Port 2022\n", Options{}, nil, "ssh -p 2200 -l inventoryuser 10.0.0.1"},
		{"block without User/Port passes the name but keeps inventory user/port",
			"Host web\n  ProxyJump bastion\n", Options{}, nil, "ssh -p 2200 -l inventoryuser web"},
		{"HostName entry counts as a match",
			"Host web\n  HostName 192.0.2.7\n", Options{}, nil, "ssh -p 2200 -l inventoryuser web"},
		{"only Port set: user stays from inventory",
			"Host web\n  Port 2222\n", Options{}, nil, "ssh -l inventoryuser web"},
		{"only User set: port stays from inventory",
			"Host web\n  User alice\n", Options{}, nil, "ssh -p 2200 web"},
		{"Include is followed",
			"Include " + inc + "\n", Options{}, nil, "ssh -p 2200 web"},
		{"Match host block",
			"Match host web\n  User viamatch\n", Options{}, nil, "ssh -p 2200 web"},
		{"Match user is evaluated without user@: no match",
			"Match host web user alice\n  Port 3333\n", Options{}, nil, "ssh -p 2200 -l inventoryuser 10.0.0.1"},
		{"Match user is evaluated with the user@ Connect will use",
			"Match host web user alice\n  Port 3333\n", Options{QueryUser: "alice"}, nil, "ssh alice@web"},
		{"Match user sees -l from passthrough",
			"Match host web user carol\n  Port 3333\n", Options{Passthrough: []string{"-l", "carol"}}, nil, "ssh web -l carol"},
		{"user@ beats a later -l, so Match user follows user@",
			"Match host web user dave\n  Port 3333\n", Options{QueryUser: "dave", Passthrough: []string{"-l", "carol"}}, nil, "ssh dave@web -l carol"},
		{"user@ beats a later -l, so Match user carol does not match",
			"Match host web user carol\n  Port 3333\n", Options{QueryUser: "dave", Passthrough: []string{"-l", "carol"}}, nil, "ssh -p 2200 dave@10.0.0.1 -l carol"},
		{"alias with a block is passed instead of the name",
			"Host w\n  User viaalias\n", Options{}, func(h model.Host) model.Host { h.Aliases = []string{"w"}; return h }, "ssh -p 2200 w"},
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
		if got != "ssh -p 2200 -l inventoryuser 10.0.0.1" {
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
	if got != "ssh -p 2200 -l inventoryuser web" {
		t.Errorf("got %q", got)
	}
}

func TestAddrNameTargetsMatchedAliasWhenProbeMatchesAlias(t *testing.T) {
	probe := scratchSSH(t, "Host web-alias\n  User alice\n")
	h := probedHost()
	h.Aliases = []string{"web-alias"}
	got := argv(t, h, Options{Addr: "name", Probe: probe})
	if got != "ssh -p 2200 web-alias" {
		t.Errorf("got %q", got)
	}
}
