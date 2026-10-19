package connect

import (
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
