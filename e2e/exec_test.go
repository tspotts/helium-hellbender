package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e, binDir, argvFile
}

// sshLine is what `hh exec --dry-run` prints for one Host: hh's two default
// options, any more, then -- and the target and the Remote command's words.
func sshLine(options, target, remote string) string {
	return "ssh " + options + " -- " + target + " " + remote + "\n"
}

const defaultOptions = "-o BatchMode=yes -o ConnectTimeout=10"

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
	if _, err := os.Stat(argv); err == nil {
		t.Error("ssh was executed during --dry-run")
	}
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
			wantArgv := append([]string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--", "web-01.example.internal"}, c.remote...)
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
		{"ConnectTimeout replaces hh's", []string{"-o", "ConnectTimeout=5"}, "-o BatchMode=yes -o ConnectTimeout=5"},
		{"the key is compared case-insensitively", []string{"-o", "connecttimeout=5"}, "-o BatchMode=yes -o connecttimeout=5"},
		{"the key may end at a space", []string{"-o", "ConnectTimeout 5"}, "-o BatchMode=yes -o 'ConnectTimeout 5'"},
		{"BatchMode replaces hh's", []string{"-o", "batchmode=no"}, "-o ConnectTimeout=10 -o batchmode=no"},
		{"another option follows hh's two", []string{"-o", "StrictHostKeyChecking=accept-new"}, defaultOptions + " -o StrictHostKeyChecking=accept-new"},
		{"two options keep their order", []string{"-o", "ServerAliveInterval=5", "--option", "StrictHostKeyChecking=accept-new"},
			defaultOptions + " -o ServerAliveInterval=5 -o StrictHostKeyChecking=accept-new"},
		{"one key given twice is kept twice", []string{"-o", "IdentityFile=a", "-o", "IdentityFile=b"},
			defaultOptions + " -o IdentityFile=a -o IdentityFile=b"},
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
	if _, err := os.Stat(argv); err == nil {
		t.Error("ssh was executed during --dry-run")
	}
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
	} {
		t.Run(c.name, func(t *testing.T) {
			r := e.runSSH(bin, nil, c.args...)
			if r.code != 2 || r.stdout != "" {
				t.Fatalf("got %+v", r)
			}
			contains(t, r.stderr, c.want)
			if _, err := os.Stat(argv); err == nil {
				t.Error("ssh was executed")
			}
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

// Running is a later slice. Until it lands, exec without --dry-run must say
// so and run nothing, rather than exit 0 having done nothing.
func TestExecWithoutDryRunRefusesAndRunsNothing(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "web-01", "--", "uname", "-r")
	if r.code != 1 || r.stdout != "" {
		t.Fatalf("got %+v", r)
	}
	contains(t, r.stderr, "--dry-run")
	if _, err := os.Stat(argv); err == nil {
		t.Error("ssh was executed")
	}
}
