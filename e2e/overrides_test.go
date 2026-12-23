package e2e

import (
	"encoding/json/v2"
	"os"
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
	"--picker-empty-choices", "--picker-selection",
	"--exec-confirm", "--no-exec-confirm",
}

func TestUsageTextNamesEverySettingFlag(t *testing.T) {
	t.Parallel()
	usage := newEnv(t).run("--help").stdout
	for _, f := range settingFlags {
		contains(t, usage, f)
	}
}

// A value flag's value is not the subcommand and has nothing to complete; a
// bool flag takes no value; every command offers the Setting flags.
func TestCompletionSkipsTheValueOfAValueFlag(t *testing.T) {
	t.Parallel()
	const subs = "sync search exec sources sample config connect clear-cache completion init example-config version"
	for _, shell := range []string{"bash", "zsh"} {
		complete := completer(t, shell)
		for _, tc := range []struct {
			want  string
			words []string
		}{
			{subs, []string{"hh", "--stale-after", "1h", ""}},
			{"", []string{"hh", "--stale-after", ""}},
			{"", []string{"hh", "--picker-layout", ""}},
			{subs, []string{"hh", "--no-warn-stale", ""}},
			{"", []string{"hh", "sync", "--tile-flow", "columns", ""}},
		} {
			if got := complete(tc.words...); got != tc.want {
				t.Errorf("%s %q = %q, want %q", shell, tc.words, got, tc.want)
			}
		}
		for _, words := range [][]string{{"hh", "-"}, {"hh", "sync", "-"}, {"hh", "search", "-"}, {"hh", "web1", "-"}} {
			if got := complete(words...); !strings.Contains(got, "--picker-layout") {
				t.Errorf("%s %q = %q, want --picker-layout among them", shell, words, got)
			}
		}
	}
}
