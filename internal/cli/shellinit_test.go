package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/picker"
)

func TestSearchCommandLineQuotesWhatTheShellWouldEat(t *testing.T) {
	for _, c := range []struct{ query, want string }{
		{"", "hh search"},
		{"devdbfailover", "hh search devdbfailover"},
		{"  web   db  ", "hh search web db"},
		{"source:gcp zone:us-east1-b", "hh search source:gcp zone:us-east1-b"},
		{"!staging", "hh search '!staging'"},
		{"name:web* env:prod$", "hh search 'name:web*' 'env:prod$'"},
		{"it's", `hh search 'it'\''s'`},
		{"=foo a=b", "hh search '=foo' a=b"},
		{"-x web", "hh search -- -x web"},
	} {
		if got := searchCommandLine(c.query); got != c.want {
			t.Errorf("searchCommandLine(%q) = %q, want %q", c.query, got, c.want)
		}
	}
}

// The shell is the judge of quoting: each quoted term, run through sh, must
// come back as exactly the term typed.
func TestSearchCommandLineSurvivesTheShell(t *testing.T) {
	terms := []string{"!x", "a*b", "$HOME", "$(id)", "`id`", `a"b`, `c\d`, "it's", "a;b", "a&b", "a|b", "<x>", "~", "=foo", "{a,b}", "#c", "é日本", "x$", "a=b", "%", "(a)"}
	line := searchCommandLine(strings.Join(terms, " "))
	args := strings.TrimPrefix(line, "hh search ")
	out, err := exec.Command("sh", "-c", `for a in `+args+`; do printf '%s\n' "$a"; done`).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n"); !slices.Equal(got, terms) {
		t.Fatalf("sh read %q back from %s", got, line)
	}
}

func TestF3PrintsTheSearchLineWithoutTheShellIntegration(t *testing.T) {
	t.Setenv(promptFileEnv, "")
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionSearch, Query: "web !db"}, nil
	})
	code, out, errs := connectWith()
	if code != ExitOK || out != "hh search web '!db'\n" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	if !strings.Contains(errs, "hh init") {
		t.Errorf("stderr should point at hh init, got %q", errs)
	}
}

func TestF3WritesTheSearchLineToThePromptFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "prompt")
	t.Setenv(promptFileEnv, f)
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionSearch, Query: "web"}, nil
	})
	code, out, errs := connectWith()
	if code != ExitOK || out != "" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	got, err := os.ReadFile(f)
	if err != nil || string(got) != "hh search web\n" {
		t.Fatalf("prompt file %q, %v", got, err)
	}
}

func TestInitPrintsTheWrapperPerShell(t *testing.T) {
	for _, sh := range []string{"zsh", "bash"} {
		code, out, errs := connectWith("init", sh)
		if code != ExitOK || !strings.Contains(out, "HH_PROMPT_FILE=$f command hh") {
			t.Errorf("init %s: code %d out %q err %q", sh, code, out, errs)
		}
	}
	if code, _, _ := connectWith("init", "fish"); code != ExitUsage {
		t.Errorf("unknown shell: code %d, want usage error", code)
	}
	if code, _, _ := connectWith("init"); code != ExitUsage {
		t.Errorf("no shell: code %d, want usage error", code)
	}
}

func TestSearchTakesTermsAfterDoubleDash(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) { return picker.Action{}, nil })
	code, out, errs := connectWith("search", "--", "-x")
	if code != ExitNoMatch || strings.Contains(errs, "unknown flag") {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
}

func TestF3HintNamesTheShellInUse(t *testing.T) {
	for shell, want := range map[string]string{"/bin/bash": "hh init bash", "/bin/zsh": "hh init zsh", "": "hh init zsh"} {
		t.Setenv("SHELL", shell)
		t.Setenv(promptFileEnv, "")
		pickerEnv(t, func(m picker.Model) (picker.Action, error) {
			return picker.Action{Kind: picker.ActionSearch, Query: "web"}, nil
		})
		if _, _, errs := connectWith(); !strings.Contains(errs, want) {
			t.Errorf("SHELL=%q: stderr %q lacks %q", shell, errs, want)
		}
	}
}

// runWrapper sources the wrapper in shell, with a fake hh first on PATH that
// leaves "hh search web" in the prompt file and exits 3, then runs script.
func runWrapper(t *testing.T, shell, wrapper, script string) string {
	t.Helper()
	return runWrapperLine(t, shell, wrapper, "hh search web\n", "", script)
}

// runWrapperLine is runWrapper with the file's contents given (as the fake hh
// writes them), and with before run in the shell ahead of the wrapper.
func runWrapperLine(t *testing.T, shell, wrapper, fileContent, before, script string) string {
	t.Helper()
	if _, err := exec.LookPath(shell); err != nil {
		t.Skipf("%s not installed", shell)
	}
	bin, tmp := t.TempDir(), t.TempDir()
	content := filepath.Join(bin, "content")
	if err := os.WriteFile(content, []byte(fileContent), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := "#!/bin/sh\ncat '" + content + "' > \"$HH_PROMPT_FILE\"\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "hh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"-c", before + "\nsource " + wrapper + "; hh; echo rc=$?; " + script}
	if shell == "zsh" {
		args = append([]string{"-f"}, args...)
	}
	cmd := exec.Command(shell, args...)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TMPDIR="+tmp)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", shell, err)
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "hh-prompt.*")); len(left) != 0 {
		t.Errorf("%s left %v behind", shell, left)
	}
	return string(out)
}

func wrapperPath(t *testing.T, shell string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hh."+shell)
	if err := os.WriteFile(p, []byte(map[string]string{"zsh": zshInit, "bash": bashInit}[shell]), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestZshWrapperPutsTheLineOnTheBufferStackAndKeepsTheExitCode(t *testing.T) {
	// `read -z` pops what `print -z` pushed, so no terminal is needed.
	out := runWrapper(t, "zsh", wrapperPath(t, "zsh"), "read -rz line; print -r -- \"line=$line\"")
	if out != "rc=3\nline=hh search web\n" {
		t.Fatalf("got %q", out)
	}
}

func TestBashWrapperKeepsTheExitCodeAndCleansUp(t *testing.T) {
	// bind needs a terminal; only the exit code and the clean-up are checked.
	out := runWrapper(t, "bash", wrapperPath(t, "bash"), "")
	if !strings.Contains(out, "rc=3\n") {
		t.Fatalf("got %q", out)
	}
}
