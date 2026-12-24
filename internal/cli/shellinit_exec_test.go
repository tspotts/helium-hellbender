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

func TestExecCommandLineQuotesWhatTheShellWouldEat(t *testing.T) {
	for _, c := range []struct{ query, want string }{
		{"devdbfailover", "hh exec devdbfailover -- "},
		{"  web   db  ", "hh exec web db -- "},
		{"web !staging env:prod", "hh exec web '!staging' env:prod -- "},
		{"source:gcp zone:us-east1-b", "hh exec source:gcp zone:us-east1-b -- "},
		{"name:web* env:prod$", "hh exec 'name:web*' 'env:prod$' -- "},
		{"it's", `hh exec 'it'\''s' -- `},
		{"=foo a=b", "hh exec '=foo' a=b -- "},
	} {
		if got, err := execCommandLine(c.query); err != nil || got != c.want {
			t.Errorf("execCommandLine(%q) = %q, %v, want %q", c.query, got, err, c.want)
		}
	}
}

// hh exec cannot be given a Term that starts with "-": "--" starts the Remote
// command, "--dry-run" or "-m" is a flag, and any other is a usage error. F3's
// guard (a -- before the Terms) does not carry over, since here -- starts the
// Remote command. So a Query with such a Term cannot be handed over as it
// stands, and F4 says so and hands over nothing, rather than a line that means
// something else ("a -- b" would run b on the Host a).
func TestExecCommandLineRefusesATermThatStartsWithADash(t *testing.T) {
	for _, query := range []string{"a -- b", "web --dry-run", "web -m 2", "-x web", "web -jq"} {
		line, err := execCommandLine(query)
		if err == nil || line != "" {
			t.Errorf("execCommandLine(%q) = %q, %v, want an error and no line", query, line, err)
			continue
		}
		if word := strings.Fields(query); !strings.Contains(err.Error(), word[slices.IndexFunc(word, isFlag)]) {
			t.Errorf("execCommandLine(%q) error %q does not name the Term", query, err)
		}
	}
}

func TestF4HandsOverNothingForATermThatStartsWithADash(t *testing.T) {
	f := filepath.Join(t.TempDir(), "prompt")
	t.Setenv(promptFileEnv, f)
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionExec, Query: "a -- b"}, nil
	})
	code, out, errs := connectWith()
	if code != ExitError || out != "" || !strings.Contains(errs, "--") {
		t.Fatalf("code %d out %q err %q, want 1, no line, and the Term named", code, out, errs)
	}
	if _, err := os.Stat(f); err == nil {
		t.Error("a prompt file was written")
	}
}

// The shell is the judge of quoting: each quoted term, run through sh, must
// come back as exactly the term typed.
func TestExecCommandLineSurvivesTheShell(t *testing.T) {
	terms := []string{"!x", "a*b", "$HOME", "$(id)", "`id`", `a"b`, `c\d`, "it's", "a;b", "a&b", "a|b", "<x>", "~", "=foo", "{a,b}", "#c", "é日本", "x$", "a=b", "%", "(a)"}
	line, err := execCommandLine(strings.Join(terms, " "))
	if err != nil {
		t.Fatal(err)
	}
	if got := shellWords(t, strings.TrimPrefix(line, "hh exec ")); !slices.Equal(got, append(slices.Clone(terms), "--")) {
		t.Fatalf("sh read %q back from %s", got, line)
	}
}

// shellWords is what sh makes of line: its words, one each.
func shellWords(t *testing.T, line string) []string {
	t.Helper()
	out, err := exec.Command("sh", "-c", `for a in `+line+`; do printf '%s\0' "$a"; done`).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}

func TestF4PrintsTheExecLineWithoutTheShellIntegration(t *testing.T) {
	t.Setenv(promptFileEnv, "")
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionExec, Query: "web !db"}, nil
	})
	code, out, errs := connectWith()
	if code != ExitOK || out != "hh exec web '!db' -- \n" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	if !strings.Contains(errs, "hh init") {
		t.Errorf("stderr should point at hh init, got %q", errs)
	}
}

func TestF4WritesTheExecLineToThePromptFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "prompt")
	t.Setenv(promptFileEnv, f)
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionExec, Query: "web !staging env:prod"}, nil
	})
	code, out, errs := connectWith()
	if code != ExitOK || out != "" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	got, err := os.ReadFile(f)
	if err != nil || string(got) != "hh exec web '!staging' env:prod -- \n" {
		t.Fatalf("prompt file %q, %v", got, err)
	}
}

// F4 and F3 leave through the same hand-off, so the hint names the shell in use.
func TestF4HintNamesTheShellInUse(t *testing.T) {
	for shell, want := range map[string]string{"/bin/bash": "hh init bash", "/bin/zsh": "hh init zsh", "": "hh init zsh"} {
		t.Setenv("SHELL", shell)
		t.Setenv(promptFileEnv, "")
		pickerEnv(t, func(m picker.Model) (picker.Action, error) {
			return picker.Action{Kind: picker.ActionExec, Query: "web"}, nil
		})
		if _, _, errs := connectWith(); !strings.Contains(errs, want) {
			t.Errorf("SHELL=%q: stderr %q lacks %q", shell, errs, want)
		}
	}
}

// The wrappers read the file with $(<file), which strips newlines only, so the
// space after -- (where the Caret lands) must reach the prompt.
func TestZshWrapperKeepsTheSpaceAfterTheDoubleDash(t *testing.T) {
	// IFS= so that read does not trim the trailing space itself.
	out := runWrapperLine(t, "zsh", wrapperPath(t, "zsh"), "hh exec web -- \n", "",
		"IFS= read -rz line; print -r -- \"line=[$line]\"")
	if out != "rc=3\nline=[hh exec web -- ]\n" {
		t.Fatalf("got %q", out)
	}
}

func TestBashWrapperKeepsTheSpaceAfterTheDoubleDash(t *testing.T) {
	// bind needs a terminal, so a function stands in for it and shows what the
	// wrapper would bind to the terminal's reply.
	out := runWrapperLine(t, "bash", wrapperPath(t, "bash"), "hh exec web -- \n", `bind() { printf 'bind[%s]\n' "$*"; }`, "")
	if !strings.Contains(out, "rc=3\n") || !strings.Contains(out, `bind["\e[0n": "hh exec web -- "]`+"\n") {
		t.Fatalf("got %q", out)
	}
}

// The line F4 hands over, with a Remote command after it and --dry-run before the --,
// is a valid hh exec that matches the Hosts the Picker showed.
func TestTheLineF4HandsOverIsAValidExecForTheSameHosts(t *testing.T) {
	f := filepath.Join(t.TempDir(), "prompt")
	t.Setenv(promptFileEnv, f)
	fakeProbe(t, "")
	var shown []string
	pickerEnvInv(t, `web-01.example.internal ansible_host=192.0.2.11
web-02.example.internal ansible_host=192.0.2.12
web-03.example.internal ansible_host=192.0.2.13
db-01.example.internal ansible_host=192.0.2.21
`, func(m picker.Model) (picker.Action, error) {
		for _, h := range m.Matches {
			shown = append(shown, h.Name)
		}
		return picker.Action{Kind: picker.ActionExec, Query: m.Query}, nil
	})
	if code, out, errs := connectWith("web", "!web-02"); code != ExitOK {
		t.Fatalf("picker: code %d out %q err %q", code, out, errs)
	}
	if want := []string{"web-01.example.internal", "web-03.example.internal"}; !slices.Equal(shown, want) {
		t.Fatalf("the Picker showed %q, want %q", shown, want)
	}

	line, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	words := shellWords(t, strings.TrimSuffix(strings.TrimPrefix(string(line), "hh exec "), "\n"))
	dash := slices.Index(words, "--")
	if dash < 0 {
		t.Fatalf("no -- in %q", line)
	}
	args := slices.Concat([]string{"exec"}, words[:dash], []string{"--dry-run"}, words[dash:], []string{"uname", "-r"})
	code, out, errs := connectWith(args...)
	if code != ExitOK {
		t.Fatalf("hh %s: code %d out %q err %q", strings.Join(args, " "), code, out, errs)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	// An FQDN beats an IP by default, so each ssh line targets the Host's name.
	if len(lines) != len(shown) {
		t.Fatalf("dry-run lines %q, want one for each of %q", lines, shown)
	}
	for i, l := range lines {
		if !strings.Contains(l, " -- "+shown[i]+" ") {
			t.Errorf("line %q is not for %s", l, shown[i])
		}
	}
	for _, l := range lines {
		if !strings.HasSuffix(l, " uname -r") {
			t.Errorf("line %q does not end in the Remote command", l)
		}
	}
}

// hh exec reads user@ on its first Term as the ssh user and searches the rest
// (as Connect does), but the Picker searches the Term as typed: "alice@x.internal"
// can match Hosts by an attribute that holds an address like that. A line that
// ran the Query "x.internal" as alice would run on other Hosts than the Picker
// showed, so F4 hands nothing over for such a first Term. Only the first Term
// is read that way.
func TestExecCommandLineRefusesAFirstTermThatReadsAsUserAtQuery(t *testing.T) {
	for _, query := range []string{"alice@example.internal", "alice@example.internal web"} {
		line, err := execCommandLine(query)
		if err == nil || line != "" {
			t.Errorf("execCommandLine(%q) = %q, %v, want an error and no line", query, line, err)
			continue
		}
		if !strings.Contains(err.Error(), "alice@example.internal") {
			t.Errorf("execCommandLine(%q) error %q does not name the Term", query, err)
		}
	}
	for _, query := range []string{"web alice@example.internal", "owner:alice@example.internal", "@web"} {
		if line, err := execCommandLine(query); err != nil || !strings.HasPrefix(line, "hh exec ") {
			t.Errorf("execCommandLine(%q) = %q, %v, want a line", query, line, err)
		}
	}
}
