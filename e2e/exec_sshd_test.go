package e2e

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A real sshd, for what a fake ssh cannot show: that the options hh puts on the
// ssh line mean what the docs say they mean to the ssh that runs them. It runs
// as the test's own user on the loopback address, with a key made for the test,
// and the test skips when this machine cannot run one (no sshd, no ssh-keygen,
// no privilege separation directory, a sandbox).
//
// What it cannot show: how the options meet a user's ssh config (RemoteCommand,
// RequestTTY). OpenSSH reads ~/.ssh/config from the passwd home, not $HOME, so
// a test cannot give it a config without touching the real one.

// realSSHD starts an sshd on a free loopback port and returns the ssh options
// that reach it (a port, a key, no known_hosts file).
func realSSHD(t *testing.T) (opts []string) {
	t.Helper()
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		sshd = "/usr/sbin/sshd"
		if _, err := os.Stat(sshd); err != nil {
			t.Skip("no sshd on this machine")
		}
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen on this machine")
	}
	dir, err := os.MkdirTemp("", "hh-sshd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, key := range []string{"host", "client"} {
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, key)).CombinedOutput(); err != nil {
			t.Skipf("ssh-keygen: %v: %s", err, out)
		}
	}
	pub, err := os.ReadFile(filepath.Join(dir, "client.pub"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "authorized_keys"), pub, 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback port: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	conf := fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey %s
AuthorizedKeysFile %s
PidFile %s
StrictModes no
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
`, port, filepath.Join(dir, "host"), filepath.Join(dir, "authorized_keys"), filepath.Join(dir, "pid"))
	confPath := filepath.Join(dir, "sshd_config")
	if err := os.WriteFile(confPath, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sshd, "-D", "-e", "-f", confPath)
	var log strings.Builder
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		t.Skipf("sshd would not start: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			c.Close()
			break
		}
		if time.Now().After(end) {
			t.Skipf("sshd did not listen within 5s: %s", log.String())
		}
	}
	return []string{
		"-o", fmt.Sprintf("Port=%d", port),
		"-o", "IdentityFile=" + filepath.Join(dir, "client"),
		"-o", "IdentitiesOnly=yes",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "StrictHostKeyChecking=no",
	}
}

// execReal runs hh exec on the one Host web-01 at the loopback address, with the
// real ssh (an empty directory first on PATH, so no fake).
func execReal(t *testing.T, e *env, bin string, sshOpts []string, command ...string) result {
	t.Helper()
	args := append([]string{"exec", "web-01", "--addr", "127.0.0.1"}, sshOpts...)
	args = append(args, "--")
	return e.runSSH(bin, nil, append(args, command...)...)
}

func realEnv(t *testing.T) (e *env, bin string, sshOpts []string) {
	t.Helper()
	opts := realSSHD(t)
	e, _, _ = execEnv(t, "")
	return e, t.TempDir(), opts
}

// What the Host printed comes back on the right streams with its exit status:
// the line mode shows stdout and stderr with the label, and the status makes
// the run exit 6.
func TestExecAgainstARealSSHD(t *testing.T) {
	e, bin, opts := realEnv(t)
	r := execReal(t, e, bin, opts, "echo out; echo err >&2; exit 7")
	if r.code != 6 {
		t.Fatalf("exit = %d, want 6 for a Host that exited 7: %+v", r.code, r)
	}
	contains(t, r.stdout, "[web-01.example.internal] out")
	contains(t, r.stderr+r.stdout, "err")

	ok := execReal(t, e, bin, opts, "echo fine")
	if ok.code != 0 {
		t.Fatalf("a command that succeeds: %+v", ok)
	}
	contains(t, ok.stdout, "[web-01.example.internal] fine")
}
