package e2e

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSSHTarget is the shell function the fake ssh scripts use to find the
// target of an Exec: the word after ssh's options (`-o k=v ... -- target`),
// without any user@. Call it as `t=$(tgt "$@")`.
const fakeSSHTarget = `tgt() {
    while [ $# -gt 0 ]; do
      case "$1" in -o) shift 2;; --) shift; break;; -*) shift;; *) break;; esac
    done
    echo "${1#*@}"
  }`

// putFakeSSHBehind renames the fake ssh in binDir to ssh-base and returns its
// path, so that a script written as the new ssh can hand every run it does not
// handle to the first fake.
func (e *env) putFakeSSHBehind(binDir string) (base string) {
	e.t.Helper()
	base = filepath.Join(binDir, "ssh-base")
	if err := os.Rename(filepath.Join(binDir, "ssh"), base); err != nil {
		e.t.Fatal(err)
	}
	return base
}

// fakeSSH installs an `ssh` script in a bin dir that records its argv (one
// per line) to argv.txt and exits with $FAKE_SSH_EXIT (default 0).
//
// Once perTargetSSH has made its directory, the fake also acts per target (the
// word after ssh's options, without any user@), which an Exec needs because it
// runs the fake many times at once: it records the argv of each run in
// fake/argv/<target>, the target in fake/runs.log, and what it read from stdin
// in fake/stdin/<target>; it prints fake/script/<target>/stdout and /stderr and
// exits with the status in /exit, after sleeping /delay seconds (or
// $FAKE_SSH_DELAY). It also counts the runs in flight: each run is a file in
// fake/inflight while it lives and appends the number of files it saw at its
// start to fake/inflight.log. With $FAKE_SSH_BARRIER=N a run waits, up to 30s,
// until N runs are in flight at once, so a test can make the peak reach a limit
// without relying on how long anything takes.
//
// A script file with ".N" added is for the Nth run of that target only (see
// scriptSSHRun).
//
// Two more files in a target's script directory make a run outlive its output:
// /hang is a number of seconds the run sleeps after printing (it writes its pid
// to fake/pids/<target> and becomes the sleep, so killing that pid ends it and
// closes its output, and it leaves the in-flight count first, because a killed
// run never reaches its EXIT trap), and /holdpipe is a number of seconds a
// background sleep started before the output lives on, inheriting the output
// pipes the way a ProxyCommand does (its pid is in fake/pids/<target>.bg).
//
// UNVERIFIED: hand-written, not a recording of ssh. It knows only the argv
// shapes hh builds (`-o k=v ... -- target words` for an Exec, `target words`
// for Connect).
func (e *env) fakeSSH() (binDir, argvFile string) {
	e.t.Helper()
	binDir = filepath.Join(e.root, "fakebin")
	argvFile = filepath.Join(e.root, "argv.txt")
	// `ssh -G` probes are logged to probes.txt and answered from gconf/<target>
	// (appended to a bare "hostname <target>" line); they never touch argv.txt.
	// $FAKE_SSH_PROBE_FAIL makes probes fail with that message.
	// UNVERIFIED: guessed shape (the `ssh -G` output is a bare "hostname" line
	// plus gconf lines; the real one lists every keyword). internal/connect's
	// scratchSSH tests run the real `ssh -G`.
	gconf := filepath.Join(e.root, "gconf")
	probes := filepath.Join(e.root, "probes.txt")
	script := `#!/bin/sh
# UNVERIFIED: hand-written fake, not a recording of ssh.
if [ "$1" = "-G" ]; then
  echo "$*" >> '` + probes + `'
  if [ -n "$FAKE_SSH_PROBE_FAIL" ]; then echo "$FAKE_SSH_PROBE_FAIL" >&2; exit 255; fi
  shift
  while [ $# -gt 0 ]; do
    case "$1" in -l|-p) shift 2;; --) shift; break;; -*) shift;; *) break;; esac
  done
  t="${1#*@}"
  echo "hostname $t"
  [ -f '` + gconf + `'/"$t" ] && cat '` + gconf + `'/"$t"
  exit 0
fi
for a in "$@"; do printf '%s\n' "$a"; done > '` + argvFile + `'
d='` + e.fakeDir() + `'
if [ -d "$d" ]; then
  ` + fakeSSHTarget + `
  t=$(tgt "$@")
  s="$d/script/$t"
  printf '%s\n' "$@" > "$d/argv/$t"
  echo "$t" >> "$d/runs.log"
  # The run's number for this target (1 for the first). A file in the script
  # directory with ".N" added (stdout.2, exit.2) is what run N does, in place of
  # the plain file, so a test can script a Host that fails once and then works.
  n=$(grep -Fxc "$t" "$d/runs.log")
  sf() { if [ -f "$s/$1.$n" ]; then echo "$s/$1.$n"; else echo "$s/$1"; fi; }
  : > "$d/inflight/$$"
  trap 'rm -f "$d/inflight/$$"' EXIT
  count() { ls "$d/inflight" | wc -l | tr -d ' '; }
  count >> "$d/inflight.log"
  # Report what stdin held; a stdin that is not at EOF would block here.
  cat > "$d/stdin/$t"
  if [ -n "$FAKE_SSH_BARRIER" ]; then
    i=0
    while [ ! -f "$d/released" ] && [ "$i" -lt 300 ]; do
      if [ "$(count)" -ge "$FAKE_SSH_BARRIER" ]; then : > "$d/released"; break; fi
      sleep 0.1
      i=$((i + 1))
    done
  fi
  if [ -f "$s/delay" ]; then sleep "$(cat "$s/delay")"
  elif [ -n "$FAKE_SSH_DELAY" ]; then sleep "$FAKE_SSH_DELAY"; fi
  if [ -f "$s/holdpipe" ]; then
    mkdir -p "$d/pids"
    sleep "$(cat "$s/holdpipe")" &
    echo $! > "$d/pids/$t.bg"
  fi
  if [ -f "$(sf stdout)" ]; then cat "$(sf stdout)"; fi
  if [ -f "$(sf stderr)" ]; then cat "$(sf stderr)" >&2; fi
  if [ -f "$s/hang" ]; then
    mkdir -p "$d/pids"
    echo $$ > "$d/pids/$t"
    rm -f "$d/inflight/$$"
    exec sleep "$(cat "$s/hang")"
  fi
  if [ -f "$(sf exit)" ]; then exit "$(cat "$(sf exit)")"; fi
fi
exit ${FAKE_SSH_EXIT:-0}
`
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "ssh"), []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
	return binDir, argvFile
}

// runSSH runs hh with a fake ssh first on PATH.
func (e *env) runSSH(binDir string, extraEnv []string, args ...string) result {
	e.t.Helper()
	return e.runSSHStdin(binDir, "", extraEnv, args...)
}

// sshCmd is hh, not yet run, with a fake ssh first on PATH.
func (e *env) sshCmd(binDir string, extraEnv []string, args ...string) *exec.Cmd {
	cmd := exec.Command(binPath, append([]string{"--config", e.config}, args...)...)
	cmd.Env = append([]string{
		"HOME=" + e.root,
		"HH_SSH_CONFIG_FILES=" + e.sshConfig,
		"PATH=" + binDir + ":" + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(e.root, "xdg-config"),
		"XDG_CACHE_HOME=" + filepath.Join(e.root, "xdg-cache"),
		"XDG_STATE_HOME=" + filepath.Join(e.root, "xdg-state"),
	}, extraEnv...)
	return cmd
}

// runSSHStdin is runSSH with hh's stdin set to stdin (empty means /dev/null).
func (e *env) runSSHStdin(binDir, stdin string, extraEnv []string, args ...string) result {
	e.t.Helper()
	cmd := e.sshCmd(binDir, extraEnv, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	return result{so.String(), se.String(), code}
}

const connectInv = `web1.example.com ansible_host=10.0.0.5
app2.example.com ansible_host=10.0.0.6 ansible_user=admin ansible_port=2222
db1.example.com
`

func connectEnv(t *testing.T) (*env, string, string) {
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("inv.ini", connectInv))
	bin, argv := e.fakeSSH()
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e, bin, argv
}

func TestDryRunSingleMatchPrintsSSHCommand(t *testing.T) {
	t.Parallel()
	e, bin, argv := connectEnv(t)
	r := e.runSSH(bin, nil, "--dry-run", "web1")
	if r.code != 0 || r.stdout != "ssh web1.example.com\n" {
		t.Fatalf("got %+v", r)
	}
	if _, err := os.Stat(argv); err == nil {
		t.Error("ssh was executed during --dry-run")
	}
}

// The inventory's ansible_user and ansible_port are Attributes: Connect passes
// no -l or -p and leaves user and port to the admin's ssh config.
func TestDryRunPassesNoUserOrPortFromTheInventory(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	r := e.runSSH(bin, nil, "--dry-run", "app2")
	if r.stdout != "ssh app2.example.com\n" {
		t.Fatalf("got %+v", r)
	}
}

func TestConnectSubcommandIsEquivalent(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	r := e.runSSH(bin, nil, "connect", "--dry-run", "web1")
	if r.code != 0 || r.stdout != "ssh web1.example.com\n" {
		t.Fatalf("got %+v", r)
	}
}

func TestConnectExecsSSHAndPassesExitCode(t *testing.T) {
	t.Parallel()
	e, bin, argv := connectEnv(t)
	r := e.runSSH(bin, []string{"FAKE_SSH_EXIT=42"}, "web1", "--", "-L", "80:x:80", "uptime")
	if r.code != 42 {
		t.Fatalf("exit = %d, %+v", r.code, r)
	}
	b, _ := os.ReadFile(argv)
	if got := strings.Fields(string(b)); strings.Join(got, " ") != "web1.example.com -L 80:x:80 uptime" {
		t.Errorf("argv = %q", got)
	}
}

func TestConnectExitZeroOnSuccess(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	if r := e.runSSH(bin, nil, "web1"); r.code != 0 {
		t.Fatalf("got %+v", r)
	}
}

func TestNoMatchExits3(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	r := e.runSSH(bin, nil, "--dry-run", "nonesuch")
	if r.code != 3 {
		t.Fatalf("got %+v", r)
	}
	contains(t, r.stderr, "no match")
}

func TestSeveralMatchesWithoutTTYPrintsMatchesAndExits4(t *testing.T) {
	t.Parallel()
	e, bin, argv := connectEnv(t)
	r := e.runSSH(bin, nil, "example")
	if r.code != 4 {
		t.Fatalf("got %+v", r)
	}
	contains(t, r.stdout, "web1.example.com")
	contains(t, r.stdout, "app2.example.com")
	if _, err := os.Stat(argv); err == nil {
		t.Error("ssh ran")
	}
}

func TestAddrOverride(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	cases := map[string]string{
		"192.0.2.9": "ssh 192.0.2.9\n",
		"name":      "ssh web1.example.com\n",
	}
	for addr, want := range cases {
		r := e.runSSH(bin, nil, "--dry-run", "--addr", addr, "web1")
		if r.stdout != want {
			t.Errorf("--addr %s: got %+v", addr, r)
		}
	}
	// a requested kind the Host lacks is an error
	r := e.runSSH(bin, nil, "--dry-run", "--addr", "external", "web1")
	if r.code != 1 {
		t.Errorf("missing kind: %+v", r)
	}
}

func TestPassthroughFollowsTheTargetUnchanged(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"plain args kept after target", []string{"--", "-A", "ls", "-l"}, "ssh app2.example.com -A ls -l\n"},
		{"-l", []string{"--", "-l", "root"}, "ssh app2.example.com -l root\n"},
		{"-p", []string{"--", "-p", "22"}, "ssh app2.example.com -p 22\n"},
		{"-o User=", []string{"--", "-o", "User=root"}, "ssh app2.example.com -o User=root\n"},
		{"-o port space", []string{"--", "-o", "port 22"}, "ssh app2.example.com -o 'port 22'\n"},
	}
	for _, c := range cases {
		r := e.runSSH(bin, nil, append([]string{"--dry-run", "app2"}, c.args...)...)
		if r.stdout != c.want {
			t.Errorf("%s: got %q want %q (%s)", c.name, r.stdout, c.want, r.stderr)
		}
	}
}

func TestUserAtQueryPrefixWins(t *testing.T) {
	t.Parallel()
	e, bin, _ := connectEnv(t)
	r := e.runSSH(bin, nil, "--dry-run", "root@app2")
	if r.stdout != "ssh root@app2.example.com\n" {
		t.Fatalf("got %+v", r)
	}
}

func TestIPOnlyHostConnectsToItsIP(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("inv.ini", "192.0.2.50\n"))
	bin, _ := e.fakeSSH()
	r := e.runSSH(bin, nil, "--dry-run", "192.0.2.50")
	if r.stdout != "ssh 192.0.2.50\n" {
		t.Fatalf("got %q %q", r.stdout, r.stderr)
	}
}

func TestAddressPreferenceSetting(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.writeConfig("[settings]\naddress_preference = [\"name\", \"internal\"]\n[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" +
		e.writeFile("inv.ini", connectInv) + "\"]\n" + invT())
	bin, _ := e.fakeSSH()
	r := e.runSSH(bin, nil, "--dry-run", "web1")
	if r.stdout != "ssh web1.example.com\n" {
		t.Fatalf("got %q %q", r.stdout, r.stderr)
	}
}
