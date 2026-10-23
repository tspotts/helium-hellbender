package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sourceStale reports whether `hh sources --json` calls the "inv" Source
// Stale, running it with the given extra arguments.
func sourceStale(t *testing.T, e *env, args ...string) bool {
	t.Helper()
	r := e.runC(append([]string{"sources", "--json"}, args...)...)
	if r.code != 0 {
		t.Fatalf("sources exit = %d: %+v", r.code, r)
	}
	var out []struct {
		Stale bool `json:"stale"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || len(out) != 1 {
		t.Fatalf("%v\n%s", err, r.stdout)
	}
	return out[0].Stale
}

func syncedEnv(t *testing.T, settings string) *env {
	t.Helper()
	e := newEnv(t)
	p := e.writeFile("a.ini", "alpha\n")
	e.inventoryConfig(p)
	body, err := os.ReadFile(e.config)
	if err != nil {
		t.Fatal(err)
	}
	e.writeConfig(settings + string(body))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync exit = %d: %+v", r.code, r)
	}
	return e
}

func TestFlagOverridesTheConfigFileAndTheFileOverridesTheDefault(t *testing.T) {
	t.Parallel()

	// No setting anywhere: the 12h default leaves fresh data fresh.
	e := syncedEnv(t, "")
	if sourceStale(t, e) {
		t.Error("default stale_after: fresh data is Stale")
	}
	// The flag beats the default.
	if !sourceStale(t, e, "--stale-after=1ns") {
		t.Error("--stale-after=1ns did not make the Scope Stale")
	}

	// The file beats the default.
	e = syncedEnv(t, "[settings]\nstale_after = \"1ns\"\n\n")
	if !sourceStale(t, e) {
		t.Error("stale_after = 1ns in the file did not make the Scope Stale")
	}
	// The flag beats the file, before or after the subcommand.
	if sourceStale(t, e, "--stale-after", "12h") {
		t.Error("--stale-after 12h did not beat stale_after = 1ns")
	}
	r := e.run("--stale-after=12h", "--config", e.config, "sources", "--json")
	if r.code != 0 {
		t.Fatalf("flag before the subcommand: %+v", r)
	}
	var out []struct {
		Stale bool `json:"stale"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || len(out) != 1 || out[0].Stale {
		t.Errorf("flag before the subcommand: %v, %+v", err, out)
	}
}

// The argv of the detached auto-sync child: the config, the run's Overrides,
// then `sync --background`.
func TestBackgroundSyncAcceptsTheOverridesItIsGiven(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n"))
	r := e.run("--config", e.config, "--stale-after=1h", "--no-warn-stale", "sync", "--background")
	if r.code != 0 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, e.runC("search").stdout, "alpha")
}

func TestOverrideIsNeverSavedToTheConfig(t *testing.T) {
	t.Parallel()
	e := syncedEnv(t, "[settings]\nstale_after = \"1ns\"\n\n")
	before, err := os.ReadFile(e.config)
	if err != nil {
		t.Fatal(err)
	}
	sourceStale(t, e, "--stale-after=12h", "--no-warn-stale")
	after, err := os.ReadFile(e.config)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("config changed:\n%s\n---\n%s", before, after)
	}
	if !sourceStale(t, e) {
		t.Error("the Override outlived its run: the next run is not back to the file's stale_after")
	}
}

func TestBadOverrideExitsWithUsageAndTheConfigFilesMessage(t *testing.T) {
	t.Parallel()
	e := syncedEnv(t, "")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--picker-layout=sideways", "sources"}, `picker_layout: unknown layout "sideways" (want stacked, side-by-side or auto)`},
		{[]string{"sources", "--address-preference=bogus"}, `address_preference: unknown address kind "bogus"`},
		{[]string{"sources", "--stale-after=soon"}, `--stale-after: time: invalid duration "soon"`},
		{[]string{"sources", "--stale-after"}, `--stale-after needs a value`},
		{[]string{"--auto-sync=false", "sources"}, `--auto-sync=false takes no value; use --auto-sync or --no-auto-sync`},
	}
	for _, c := range cases {
		r := e.runC(c.args...)
		if r.code != 2 {
			t.Errorf("%q: exit = %d, want 2: %+v", c.args, r.code, r)
		}
		contains(t, r.stderr, c.want)
		if r.stdout != "" {
			t.Errorf("%q: stdout = %q, want none", c.args, r.stdout)
		}
	}
}

// settingFlags is every Setting flag, as the usage text and the completion
// scripts must name it.
var settingFlags = []string{
	"--auto-sync", "--no-auto-sync",
	"--stale-after", "--retry-after",
	"--warn-stale", "--no-warn-stale",
	"--address-preference",
	"--probe-ssh-config", "--no-probe-ssh-config",
	"--picker-layout", "--tile-flow", "--picker-highlight",
	"--picker-autocomplete", "--no-picker-autocomplete",
	"--picker-empty-choices",
}

func TestUsageTextNamesEverySettingFlag(t *testing.T) {
	t.Parallel()
	usage := newEnv(t).run("--help").stdout
	for _, f := range settingFlags {
		contains(t, usage, f)
	}
}

// completeBash runs the bash completion function with the given words, the
// last being the one under the cursor, and returns the candidates.
func completeBash(t *testing.T, e *env, words ...string) []string {
	t.Helper()
	script := e.run("completion", "bash").stdout
	f := filepath.Join(t.TempDir(), "hh.bash")
	if err := os.WriteFile(f, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = fmt.Sprintf("%q", w)
	}
	driver := fmt.Sprintf("source %q\nCOMP_WORDS=(%s)\nCOMP_CWORD=%d\n_hh_complete\nprintf '%%s\\n' \"${COMPREPLY[@]}\"\n",
		f, strings.Join(quoted, " "), len(words)-1)
	cmd := exec.Command("bash", "-c", driver)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + e.root}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, out)
	}
	return lines(string(out))
}

func TestCompleteSkipsTheValueOfAValueFlag(t *testing.T) {
	t.Parallel()
	e := seedCompletionEnv(t)
	// "1h" is the flag's value, so the subcommand is sync: Source names.
	r := e.runC("__complete", "--stale-after", "1h", "sync", "")
	equalLines(t, r.stdout, "inv", "inv2")
	// A bool flag has no value, so the next word is the subcommand.
	r = e.runC("__complete", "--no-warn-stale", "sync", "")
	equalLines(t, r.stdout, "inv", "inv2")
	// The word under the cursor is the flag's value: nothing to offer.
	r = e.runC("__complete", "--picker-layout", "")
	equalLines(t, r.stdout)
}

// completeZsh runs the zsh completion function with the given words, the last
// being the one under the cursor, and returns what it handed to compadd.
// compadd, _files and compdef are stubs: the completion system is not loaded.
func completeZsh(t *testing.T, e *env, words ...string) []string {
	t.Helper()
	script := e.run("completion", "zsh").stdout
	f := filepath.Join(t.TempDir(), "hh.zsh")
	if err := os.WriteFile(f, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = fmt.Sprintf("%q", w)
	}
	driver := fmt.Sprintf(`compdef() { :; }
_files() { :; }
compadd() {
	local n
	if [[ $1 == -a ]]; then
		shift
		for n in "$@"; do print -l -- ${(P)n}; done
	else
		print -l -- "$@"
	fi
}
source %q
words=(%s)
CURRENT=%d
_hh
`, f, strings.Join(quoted, " "), len(words))
	cmd := exec.Command("zsh", "-f", "-c", driver)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + e.root}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("zsh: %v\n%s", err, out)
	}
	return lines(string(out))
}

func TestZshCompletionSkipsTheValueOfAValueFlag(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not installed")
	}
	e := seedCompletionEnv(t)
	has := func(got []string, want string) bool {
		for _, g := range got {
			if g == want {
				return true
			}
		}
		return false
	}
	// "1h" is the flag's value, not the subcommand, so subcommands still come.
	if got := completeZsh(t, e, "hh", "--stale-after", "1h", ""); !has(got, "sync") {
		t.Errorf("hh --stale-after 1h <TAB> = %q, want the subcommands", got)
	}
	// Nothing to complete in a value position.
	if got := completeZsh(t, e, "hh", "--stale-after", ""); len(got) != 0 {
		t.Errorf("hh --stale-after <TAB> = %q, want none", got)
	}
	// A bool flag takes no value: the next word is still the subcommand.
	if got := completeZsh(t, e, "hh", "--no-warn-stale", ""); !has(got, "sync") {
		t.Errorf("hh --no-warn-stale <TAB> = %q, want the subcommands", got)
	}
	// Every subcommand offers the Setting flags.
	for _, words := range [][]string{{"hh", "-"}, {"hh", "sync", "-"}, {"hh", "search", "-"}, {"hh", "web1", "-"}} {
		if got := completeZsh(t, e, words...); !has(got, "--picker-layout") {
			t.Errorf("%q<TAB> = %q, want --picker-layout among them", words, got)
		}
	}
}

func TestBashCompletionSkipsTheValueOfAValueFlag(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	e := seedCompletionEnv(t)
	// The value "1h" is not the subcommand, so "sy" still completes to sync.
	got := completeBash(t, e, "hh", "--stale-after", "1h", "sy")
	if strings.Join(got, ",") != "sync" {
		t.Errorf("hh --stale-after 1h sy<TAB> = %q, want sync", got)
	}
	// Nothing to complete in a value position.
	if got := completeBash(t, e, "hh", "--stale-after", ""); len(got) != 0 {
		t.Errorf("hh --stale-after <TAB> = %q, want none", got)
	}
	// A bool flag takes no value: the next word is still the subcommand.
	got = completeBash(t, e, "hh", "--no-warn-stale", "sy")
	if strings.Join(got, ",") != "sync" {
		t.Errorf("hh --no-warn-stale sy<TAB> = %q, want sync", got)
	}
	// Every subcommand offers the Setting flags.
	for _, words := range [][]string{{"hh", "--pick"}, {"hh", "sync", "--pick"}, {"hh", "search", "--pick"}, {"hh", "web1", "--pick"}} {
		got := completeBash(t, e, words...)
		if !strings.Contains(strings.Join(got, " "), "--picker-layout") {
			t.Errorf("%q<TAB> = %q, want --picker-layout among them", words, got)
		}
	}
}
