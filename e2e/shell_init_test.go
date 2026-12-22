package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellInitPrintsWithoutConfigAndParses(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"zsh", "bash"} {
		r := newEnv(t).run("shell-init", shell)
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("%s: %+v", shell, r)
		}
		contains(t, r.stdout, "hhq")
		// No key is bound unless asked for.
		notContains(t, r.stdout, "bindkey")
		notContains(t, r.stdout, "bind -x")
		parses(t, shell, r.stdout)
	}
}

func TestShellInitBindsTheKeyOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	z := newEnv(t).run("shell-init", "zsh", "--key", "^X^H")
	if z.code != 0 {
		t.Fatalf("zsh: %+v", z)
	}
	contains(t, z.stdout, "bindkey '^X^H' _hh_pick_widget")
	parses(t, "zsh", z.stdout)

	// bash reads readline notation; ^X^H is written \C-x\C-h there.
	b := newEnv(t).run("shell-init", "bash", "--key", "^X^H")
	if b.code != 0 {
		t.Fatalf("bash: %+v", b)
	}
	contains(t, b.stdout, `((BASH_VERSINFO[0] >= 4)) && bind -x '"\C-x\C-h": _hh_pick_widget'`)
	parses(t, "bash", b.stdout)
}

func TestShellInitUsageErrors(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"shell-init"},
		{"shell-init", "fish"},
		{"shell-init", "zsh", "extra"},
		{"shell-init", "zsh", "--key"},
		{"shell-init", "zsh", "--key", "a'b"},
		{"shell-init", "bash", "--key", `a"b`},
		{"shell-init", "zsh", "--key", "a\nb"},
		{"shell-init", "zsh", "--key", ""},
	} {
		r := newEnv(t).run(args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("%q: %+v", args, r)
		}
		contains(t, r.stderr, "shell-init")
	}
}

func parses(t *testing.T, shell, script string) {
	t.Helper()
	if _, err := exec.LookPath(shell); err != nil {
		t.Logf("skipping %s -n: not installed", shell)
		return
	}
	f := filepath.Join(t.TempDir(), "script."+shell)
	if err := os.WriteFile(f, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(shell, "-n", f).CombinedOutput(); err != nil {
		t.Errorf("%s -n: %v\n%s", shell, err, out)
	}
}

// driverScript runs an interactive shell on a pty, sends each step and waits
// for its marker in the output that follows. Typed text is echoed, so markers
// are computed output (MARK$((40+2)) echoes as itself and prints MARK42).
const driverScript = `
import json, os, pty, select, sys, time
shell = sys.argv[1:]
steps = json.load(sys.stdin)
pid, fd = pty.fork()
if pid == 0:
    os.execvp(shell[0], shell)
buf = b""
def read_until(marker, seconds):
    global buf
    start = len(buf)
    end = time.time() + seconds
    while time.time() < end:
        if marker and marker.encode() in buf[start:]:
            return True
        r, _, _ = select.select([fd], [], [], 0.1)
        if r:
            try:
                data = os.read(fd, 4096)
            except OSError:
                break
            if not data:
                break
            buf += data
    return not marker
code = 0
for s in steps:
    os.write(fd, s["send"].encode())
    if not read_until(s.get("wait", ""), 10 if s.get("wait") else 0.6):
        code = 3
        break
try:
    os.kill(pid, 9)
except OSError:
    pass
sys.stdout.write(buf.decode("utf-8", "replace"))
sys.exit(code)
`

type step struct {
	Send string `json:"send"`
	Wait string `json:"wait,omitempty"`
}

// shellRun starts shell (with args) on a pty, with a stub hh first on PATH.
// The stub's `__pick` logs its arguments to the returned file and prints
// pickLine, or exits 1 when pickLine is empty; `search` prints RAN: and its
// arguments; `shell-init` is the real hh. It returns the pty transcript.
func shellRun(t *testing.T, shell []string, pickLine string, steps []step) (transcript, pickLog string) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	if _, err := exec.LookPath(shell[0]); err != nil {
		t.Skipf("%s not installed", shell[0])
	}
	dir := t.TempDir()
	pickLog = filepath.Join(dir, "pick.log")
	stub := `#!/bin/sh
case "$1" in
shell-init) exec "` + binPath + `" "$@" ;;
__pick)
  echo "$@" > "` + pickLog + `"
  # Like the real Picker, which needs stdin and stderr on a terminal.
  { [ -t 0 ] && [ -t 2 ]; } || { echo "hh: the Picker needs a terminal" >&2; exit 1; }
  [ -n "$PICK_LINE" ] || exit 1
  echo "$PICK_LINE" ;;
search) shift; echo "RAN:$*" ;;
esac
`
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "hh"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	in, _ := json.Marshal(steps)
	cmd := exec.Command("python3", append([]string{"-I", "-c", driverScript}, shell...)...)
	cmd.Stdin = strings.NewReader(string(in))
	cmd.Env = []string{
		"HOME=" + dir,
		"PATH=" + bin + ":" + os.Getenv("PATH"),
		"PICK_LINE=" + pickLine,
		"TERM=xterm",
		"PS1=$ ",
		"PROMPT=$ ",
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %v\n%s", shell, err, out)
	}
	log, _ := os.ReadFile(pickLog)
	return string(out), strings.TrimSpace(string(log))
}

var zshArgs = []string{"zsh", "-f", "-i"}

// bash4 is an interactive bash 4 or later (macOS ships 3.2; Homebrew has 5),
// or skips the test.
func bash4(t *testing.T) []string {
	t.Helper()
	for _, p := range []string{"bash", "/opt/homebrew/bin/bash", "/usr/local/bin/bash"} {
		path, err := exec.LookPath(p)
		if err != nil {
			continue
		}
		out, err := exec.Command(path, "-c", "echo $BASH_VERSINFO").Output()
		if err == nil && strings.TrimSpace(string(out)) >= "4" {
			return []string{path, "--norc", "--noprofile", "-i"}
		}
	}
	t.Skip("no bash 4 or later installed")
	return nil
}

// hhq runs the Picker, puts the Search command on the next prompt, and that
// line is what runs when Enter is pressed.
func TestHhqLeavesTheSearchCommandOnTheNextPromptInZsh(t *testing.T) {
	t.Parallel()
	out, log := shellRun(t, zshArgs, "hh search from-stub", []step{
		{Send: `eval "$(hh shell-init zsh)"` + "\n"},
		{Send: "hhq abc\n"},
		{Send: "\n", Wait: "RAN:from-stub"},
	})
	if log != "__pick abc" {
		t.Errorf("hh was run as %q, want __pick abc\n%s", log, out)
	}
}

func TestHhqLeavesTheSearchCommandOnTheNextPromptInBash(t *testing.T) {
	t.Parallel()
	out, log := shellRun(t, bash4(t), "hh search from-stub", []step{
		{Send: `eval "$(hh shell-init bash)"` + "\n"},
		{Send: "hhq abc\n"},
		{Send: "\n", Wait: "RAN:from-stub"},
	})
	if log != "__pick abc" {
		t.Errorf("hh was run as %q, want __pick abc\n%s", log, out)
	}
}

// bash before 4 has no read -i, so hhq prints the line for copying.
func TestHhqPrintsTheLineInBashWithoutReadI(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("/bin/bash", "-c", "echo $BASH_VERSINFO").Output(); err != nil || strings.TrimSpace(string(out)) != "3" {
		t.Skip("/bin/bash is not bash 3")
	}
	out, _ := shellRun(t, []string{"/bin/bash", "--norc", "--noprofile", "-i"}, "hh search from-stub", []step{
		{Send: `eval "$(hh shell-init bash)"` + "\n"},
		{Send: "hhq abc; echo END$((40+2))\n", Wait: "END42"},
	})
	contains(t, out, "hh search from-stub")
	notContains(t, out, "RAN:")
}

// The Shell widget hands the prompt to the Picker, and the result replaces it.
func TestShellWidgetSeedsFromThePromptAndReplacesIt(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"zsh", "bash"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, log := shellRun(t, shellArgs(t, name), "hh search picked | cat", []step{
				{Send: `eval "$(hh shell-init ` + name + ` --key '^X^H')"` + "\n"},
				{Send: "hh search devdb | cat"},
				{Send: "\x18\x08"},
				{Send: "\n", Wait: "RAN:picked"},
			})
			if log != "__pick --prompt hh search devdb | cat" {
				t.Errorf("hh was run as %q\n%s", log, out)
			}
		})
	}
}

// Esc in the Picker leaves what was typed as it was.
func TestShellWidgetLeavesThePromptAloneWhenThePickerIsCancelled(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"zsh", "bash"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, _ := shellRun(t, shellArgs(t, name), "", []step{
				{Send: `eval "$(hh shell-init ` + name + ` --key '^X^H')"` + "\n"},
				{Send: "echo KEPT$((40+2))"},
				{Send: "\x18\x08"},
				{Send: "\n", Wait: "KEPT42"},
			})
			if !strings.Contains(out, "KEPT42") {
				t.Errorf("the typed line did not survive\n%s", out)
			}
		})
	}
}

func shellArgs(t *testing.T, name string) []string {
	if name == "zsh" {
		return zshArgs
	}
	return bash4(t)
}
