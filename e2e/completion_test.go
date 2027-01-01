package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func lines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestCompletionScriptsPrintWithoutConfig(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"zsh", "bash"} {
		r := newEnv(t).run("completion", shell)
		if r.code != 0 || strings.TrimSpace(r.stdout) == "" || r.stderr != "" {
			t.Errorf("%s: %+v", shell, r)
		}
		notContains(t, r.stdout, "__complete")
	}
}

func TestCompletionUnknownOrMissingShellIsUsageError(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"completion"}, {"completion", "fish"}, {"completion", "zsh", "extra"}} {
		r := newEnv(t).run(args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("%v: %+v", args, r)
		}
		contains(t, r.stderr, "completion")
	}
}

func TestCompletionScriptsParse(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"zsh", "bash"} {
		if _, err := exec.LookPath(shell); err != nil {
			t.Logf("skipping %s: not installed", shell)
			continue
		}
		script := newEnv(t).run("completion", shell).stdout
		f := filepath.Join(t.TempDir(), "script."+shell)
		if err := os.WriteFile(f, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(shell, "-n", f).CombinedOutput(); err != nil {
			t.Errorf("%s -n: %v\n%s", shell, err, out)
		}
	}
}

// The scripts hard-code subcommands and flags, so they must name everything
// the usage text names, on the overview and on the exec page.
// usageSubcommands lists the subcommand words in the overview's COMMANDS
// section. The bare "[connect]" form is not a word of its own.
func usageSubcommands(usage string) []string {
	var subs []string
	inCommands := false
	for _, l := range lines(usage) {
		if m := headingRE.FindStringSubmatch(l); m != nil {
			inCommands = m[1] == "COMMANDS"
			continue
		}
		if inCommands && strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "   ") {
			if w := strings.Fields(l)[0]; !strings.HasPrefix(w, "[") {
				subs = append(subs, w)
			}
		}
	}
	return subs
}

func TestCompletionScriptsCoverUsageText(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	usage := e.run("--help").stdout
	want := usageSubcommands(usage)
	usage += e.run("exec", "--help").stdout
	want = append(want, "connect") // the usage text shows it as the optional "[connect]"
	for _, m := range regexp.MustCompile(`--[a-z][a-z-]*`).FindAllString(usage, -1) {
		if m != "--background" { // internal flag, deliberately not offered
			want = append(want, m)
		}
	}
	if len(want) < 8 {
		t.Fatalf("parsed too little from usage: %v", want)
	}
	for _, shell := range []string{"zsh", "bash"} {
		script := e.run("completion", shell).stdout
		for _, w := range want {
			if !regexp.MustCompile(`(^|[^A-Za-z-])` + regexp.QuoteMeta(w) + `($|[^A-Za-z-])`).MatchString(script) {
				t.Errorf("%s script is missing %q", shell, w)
			}
		}
	}
}

// stubHH writes an `hh` that records every call in a marker file and prints a
// Host name, so a script that shells out to hh for candidates is caught both
// by the marker and by the extra candidate.
func stubHH(t *testing.T) (dir, marker string) {
	t.Helper()
	dir = t.TempDir()
	marker = filepath.Join(dir, "called")
	script := fmt.Sprintf("#!/bin/sh\ntouch %q\necho web1\n", marker)
	if err := os.WriteFile(filepath.Join(dir, "hh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, marker
}

// completer runs the script for shell against words and returns what it
// offered. It fails the test if the script ran hh.
func completer(t *testing.T, shell string) func(words ...string) string {
	t.Helper()
	if _, err := exec.LookPath(shell); err != nil {
		t.Skipf("%s not installed", shell)
	}
	e := newEnv(t)
	script := e.writeFile("hh."+shell, e.run("completion", shell).stdout)
	stubs, marker := stubHH(t)
	return func(words ...string) string {
		t.Helper()
		quoted := make([]string, len(words))
		for i, w := range words {
			quoted[i] = fmt.Sprintf("%q", w)
		}
		var cmd *exec.Cmd
		if shell == "bash" {
			cmd = exec.Command("bash", "-c", fmt.Sprintf(
				`source %q; COMP_WORDS=(%s); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _hh_complete; printf '%%s\n' "${COMPREPLY[@]}"`,
				script, strings.Join(quoted, " ")))
		} else {
			// compdef and compadd only exist inside a live completion widget,
			// so stub them to print what the script would have offered.
			cmd = exec.Command("zsh", "-fc", fmt.Sprintf(
				`compdef() { : }
compadd() { local n; if [[ $1 == -a ]]; then shift; for n in "$@"; do print -rl -- ${(P)n}; done; else print -rl -- "$@"; fi }
source %q
words=(%s); CURRENT=${#words}; _hh`,
				script, strings.Join(quoted, " ")))
		}
		cmd.Env = []string{"HOME=" + e.root, "PATH=" + stubs + ":" + os.Getenv("PATH")}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", words, err, out)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%v: the script ran hh", words)
		}
		return strings.Join(lines(string(out)), " ")
	}
}

// withSettingFlags is a command's own flags followed by every Setting flag,
// in the order the scripts offer them.
func withSettingFlags(own string) string {
	return own + " " + strings.Join(settingFlags, " ")
}

// Completion offers only what the CLI itself defines: subcommands, flags and
// the shells `hh completion` takes. Host and Source names are never offered,
// and the scripts never run hh to find candidates.
func TestCompletionOffersOnlySubcommandsAndFlags(t *testing.T) {
	t.Parallel()
	const subs = "sync search exec sources sample config connect clear-cache completion init example-config version"
	for _, shell := range []string{"bash", "zsh"} {
		complete := completer(t, shell)
		for _, tc := range []struct {
			want  string
			words []string
		}{
			{subs, []string{"hh", ""}},
			{"", []string{"hh", "sync", ""}},
			{"", []string{"hh", "connect", "web"}},
			{"", []string{"hh", "search", ""}},
			{"", []string{"hh", "clear-cache", ""}},
			{"", []string{"hh", "version", ""}},
			{"inventory gcp chef relbase", []string{"hh", "example-config", ""}},
			{"", []string{"hh", "sources", ""}},
			{"zsh bash", []string{"hh", "completion", ""}},
			{withSettingFlags("--config"), []string{"hh", "sync", "-"}},
			{withSettingFlags("--long --json --config"), []string{"hh", "search", "-"}},
			{withSettingFlags("--count --host --scope --config"), []string{"hh", "sample", "-"}},
			{"", []string{"hh", "sample", "--count", ""}},
			{withSettingFlags("--addr --dry-run --config"), []string{"hh", "connect", "-"}},
			{withSettingFlags("--addr --anonymous --diff --dry-run --fail-fast --group --join --max-jobs --one-per-line --option --probe --quiet --retries --retry-delay --timeout --trim --config"), []string{"hh", "exec", "-"}},
			{"", []string{"hh", "exec", "web", "-m", "-"}},
			{"", []string{"hh", "exec", "web", "--max-jobs", "-"}},
			{"", []string{"hh", "exec", "web", "-o", "-"}},
			{"", []string{"hh", "exec", "web", "--option", "-"}},
			{"", []string{"hh", "exec", "web", "--addr", ""}},
			{"", []string{"hh", "exec", "web", "--", "uname", "-"}},
		} {
			if got := complete(tc.words...); got != tc.want {
				t.Errorf("%s %v = %q, want %q", shell, tc.words, got, tc.want)
			}
		}
	}
	if got := completer(t, "bash")("hh", "s"); got != "sync search sources sample" {
		t.Errorf("bash first word = %q", got)
	}
}
