package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

// gconf makes the fake ssh answer `ssh -G <target>` with extra config lines.
func (e *env) gconf(target, lines string) {
	e.t.Helper()
	dir := filepath.Join(e.root, "gconf")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, target), []byte(lines), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) probeCount() int {
	b, err := os.ReadFile(filepath.Join(e.root, "probes.txt"))
	if err != nil {
		return 0
	}
	n := 0
	for _, c := range b {
		if c == '\n' {
			n++
		}
	}
	return n
}

func TestProbeMatchPassesNameAndDefersUserAndPort(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	e.gconf("web2.example.com", "user alice\nport 2022\n")
	r := e.runSSH(bin, nil, "--dry-run", "web2")
	if r.code != 0 || r.stdout != "ssh web2.example.com\n" {
		t.Fatalf("got %+v", r)
	}
	if n := e.probeCount(); n != 2 {
		t.Errorf("probes = %d", n)
	}
}

func TestProbeWithoutMatchKeepsAddressUserAndPort(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	r := e.runSSH(bin, nil, "--dry-run", "web2")
	if r.stdout != "ssh -p 2222 -l admin web2.example.com\n" {
		t.Fatalf("got %+v", r)
	}
}

func TestProbeUsesQueryUserAtHost(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	e.runSSH(bin, nil, "--dry-run", "root@web1")
	b, _ := os.ReadFile(filepath.Join(e.root, "probes.txt"))
	contains(t, string(b), "-G -- root@web1.example.com")
}

func TestProbeFailureExits1WithSSHMessage(t *testing.T) {
	t.Parallel()
	e, bin, argv := connectEnv(t)
	r := e.runSSH(bin, []string{"FAKE_SSH_PROBE_FAIL=line 3: Bad configuration option: bogus"}, "web1")
	if r.code != 1 {
		t.Fatalf("got %+v", r)
	}
	contains(t, r.stderr, "Bad configuration option: bogus")
	if _, err := os.Stat(argv); err == nil {
		t.Error("ssh ran after a failed probe")
	}
}

func TestProbeSSHConfigFalseDisablesProbing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\nprobe_ssh_config = false\n[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" +
		e.writeFile("inv.ini", connectInv) + "\"]\n")
	bin, _ := e.fakeSSH()
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	e.gconf("web2.example.com", "user alice\n")
	r := e.runSSH(bin, []string{"FAKE_SSH_PROBE_FAIL=boom"}, "--dry-run", "web2")
	if r.code != 0 || r.stdout != "ssh -p 2222 -l admin web2.example.com\n" {
		t.Fatalf("got %+v", r)
	}
	if n := e.probeCount(); n != 0 {
		t.Errorf("probes = %d", n)
	}
}

func TestExplicitAddrIPSkipsProbing(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	r := e.runSSH(bin, []string{"FAKE_SSH_PROBE_FAIL=boom"}, "--dry-run", "--addr", "192.0.2.9", "web1")
	if r.code != 0 || r.stdout != "ssh 192.0.2.9\n" {
		t.Fatalf("got %+v", r)
	}
	if n := e.probeCount(); n != 0 {
		t.Errorf("probes = %d", n)
	}
}
