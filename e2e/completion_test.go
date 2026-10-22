package e2e

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// seedCompletionEnv syncs an inventory Source with two Hosts, one of which
// has an alias (the same machine appears as "web1" and "web1.corp.example.com").
func seedCompletionEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	a := e.writeFile("inv/a.ini", "web1 ansible_host=203.0.113.5\n")
	b := e.writeFile("inv/b.ini", "web1.corp.example.com ansible_host=203.0.113.5\n[other]\ndb1 ansible_host=198.51.100.7\n")
	e.writeConfig(fmt.Sprintf("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [%q, %q]\n\n[[source]]\nname = \"inv2\"\ntype = \"inventory\"\npaths = [%q]\n", a, b, a))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e
}

func lines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func equalLines(t *testing.T, got string, want ...string) {
	t.Helper()
	if g := lines(got); strings.Join(g, "\n") != strings.Join(want, "\n") {
		t.Errorf("candidates = %q, want %q", g, want)
	}
}

func TestCompletionScriptsPrintWithoutConfig(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"zsh", "bash"} {
		r := newEnv(t).run("completion", shell)
		if r.code != 0 || strings.TrimSpace(r.stdout) == "" || r.stderr != "" {
			t.Errorf("%s: %+v", shell, r)
		}
		contains(t, r.stdout, "__complete")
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
// the usage text names.
// usageSubcommands lists the subcommand words in the usage text's commands
// section. The bare "[connect]" form is not a word of its own.
func usageSubcommands(usage string) []string {
	var subs []string
	inCommands := false
	for _, l := range lines(usage) {
		if strings.HasPrefix(l, "commands:") {
			inCommands = true
			continue
		}
		if strings.HasPrefix(l, "flags:") {
			inCommands = false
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

func TestCompleteHostsAtFirstWordAndAfterConnectAndSearch(t *testing.T) {
	t.Parallel()
	e := seedCompletionEnv(t)
	for _, words := range [][]string{{""}, {"connect", ""}, {"search", ""}, {"web1", ""}} {
		r := e.runC(append([]string{"__complete"}, words...)...)
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("%v: %+v", words, r)
		}
		equalLines(t, r.stdout, "db1", "web1", "web1.corp.example.com")
	}
}

func TestCompleteHostsMatchByPrefixOnNamesAndAliases(t *testing.T) {
	t.Parallel()
	e := seedCompletionEnv(t)
	r := e.runC("__complete", "connect", "web1")
	equalLines(t, r.stdout, "web1", "web1.corp.example.com")
	r = e.runC("__complete", "web1.c")
	equalLines(t, r.stdout, "web1.corp.example.com")
	// prefix only: no substring matching, no addresses
	for _, cur := range []string{"corp", "203.0"} {
		equalLines(t, e.runC("__complete", cur).stdout)
	}
}

func TestCompleteSourceNamesAfterSync(t *testing.T) {
	t.Parallel()
	e := seedCompletionEnv(t)
	equalLines(t, e.runC("__complete", "sync", "").stdout, "inv", "inv2")
	equalLines(t, e.runC("__complete", "sync", "inv2").stdout, "inv2")
	equalLines(t, e.runC("__complete", "sync", "inv", "").stdout, "inv", "inv2")
}

// A relbase Source is offered for `hh sync` by its configured name, like any
// Source, and the Hosts it produced are offered by FQDN and alias like any
// Host. The Source is named unlike its type so the candidate can only be the
// name.
func TestCompleteOffersARelbaseSourceNameAfterSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	inv := e.writeFile("a.ini", "web1 ansible_host=203.0.113.5\n")
	e.writeConfig(inventorySource(inv) +
		"[[source]]\nname = \"relbase-dev\"\ntype = \"relbase\"\nurl = \"" + f.url("/mysqld") + "\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}

	equalLines(t, e.runC("__complete", "sync", "").stdout, "inv", "relbase-dev")
	equalLines(t, e.runC("__complete", "sync", "rel").stdout, "relbase-dev")
	equalLines(t, e.runC("__complete", "sync", "relbase-dev", "").stdout, "inv", "relbase-dev")
	equalLines(t, e.runC("__complete", "connect", "devdbcerts001b").stdout, "devdbcerts001b", certsB)
}

func TestCompleteOffersNothingWhereNothingApplies(t *testing.T) {
	t.Parallel()
	e := seedCompletionEnv(t)
	for _, words := range [][]string{
		{"clear-cache", ""},
		{"sources", ""},
		{"completion", ""},
		{"--config", ""},              // the shell falls back to filenames
		{"connect", "--addr", ""},     // value of --addr
		{"connect", "web1", "--", ""}, // ssh passthrough
		{"search", "-"},               // flags are the script's job
	} {
		r := e.run(append([]string{"--config", e.config, "__complete"}, words...)...)
		if r.code != 0 || r.stdout != "" || r.stderr != "" {
			t.Errorf("%v: %+v", words, r)
		}
	}
}

func TestCompleteCapsHostCandidates(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	var b strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&b, "host%04d\n", i)
	}
	e.inventoryConfig(e.writeFile("big.ini", b.String()))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	got := lines(e.runC("__complete", "host").stdout)
	if len(got) != 300 || got[0] != "host0000" || got[299] != "host0299" {
		t.Errorf("got %d candidates, first %q last %q", len(got), got[0], got[len(got)-1])
	}
}

func TestCompleteIsSilentWithoutConfigOrCache(t *testing.T) {
	t.Parallel()
	e := newEnv(t) // no config file
	for _, words := range [][]string{{""}, {"sync", ""}, {"connect", "x"}} {
		if r := e.runC(append([]string{"__complete"}, words...)...); r.code != 0 || r.stdout != "" || r.stderr != "" {
			t.Errorf("no config %v: %+v", words, r)
		}
	}
	e.inventoryConfig(e.writeFile("a.ini", "alpha\n")) // config, but no Cache yet
	for _, words := range [][]string{{""}, {"connect", ""}} {
		if r := e.runC(append([]string{"__complete"}, words...)...); r.code != 0 || r.stdout != "" || r.stderr != "" {
			t.Errorf("no cache %v: %+v", words, r)
		}
	}
	equalLines(t, e.runC("__complete", "sync", "").stdout, "inv")
	if _, err := os.Stat(filepath.Join(e.root, "xdg-cache", "hh", "cache.db")); err == nil {
		t.Error("__complete created the Cache")
	}
}

func TestCompleteNeverSyncsOrWarnsAboutStaleData(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.writeFile("a.ini", "alpha\n")
	e.settingsConfig("auto_sync = true\nstale_after = \"1ns\"", a)
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	e.writeFile("a.ini", "alpha\nbeta\n")

	r := e.runC("__complete", "")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	equalLines(t, r.stdout, "alpha") // the Cache, not the file

	time.Sleep(500 * time.Millisecond) // a background Sync would have started by now
	if _, err := os.Stat(filepath.Join(e.root, "xdg-state", "hh", "sync.log")); err == nil {
		t.Error("__complete started a background Sync")
	}
}

func TestCompleteIsNotListedInUsage(t *testing.T) {
	t.Parallel()
	notContains(t, newEnv(t).run("--help").stdout, "__complete")
}

// Drives the real bash script against the real binary, so the argv the script
// builds for `hh --config FILE __complete words...` is exercised end to end.
func TestBashCompletionScriptOffersNamesFromTheCache(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	e := seedCompletionEnv(t)
	script := e.writeFile("hh.bash", e.run("completion", "bash").stdout)
	complete := func(words ...string) []string {
		t.Helper()
		quoted := make([]string, len(words))
		for i, w := range words {
			quoted[i] = fmt.Sprintf("%q", w)
		}
		cmd := exec.Command("bash", "-c", fmt.Sprintf(
			`source %q; COMP_WORDS=(%s); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _hh_complete; printf '%%s\n' "${COMPREPLY[@]}"`,
			script, strings.Join(quoted, " ")))
		cmd.Env = []string{
			"HOME=" + e.root,
			"PATH=" + filepath.Dir(binPath) + ":" + os.Getenv("PATH"),
			"XDG_CACHE_HOME=" + filepath.Join(e.root, "xdg-cache"),
			"XDG_STATE_HOME=" + filepath.Join(e.root, "xdg-state"),
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", words, err, out)
		}
		return lines(string(out))
	}
	join := func(l []string) string { return strings.Join(l, " ") }

	if got := join(complete("hh", "--config", e.config, "sync", "")); got != "inv inv2" {
		t.Errorf("sync sources = %q", got)
	}
	if got := join(complete("hh", "--config", e.config, "connect", "web1")); got != "web1 web1.corp.example.com" {
		t.Errorf("connect hosts = %q", got)
	}
	if got := join(complete("hh", "--config", e.config, "s")); got != "sync search sources" {
		t.Errorf("first word = %q", got)
	}
	if got := join(complete("hh", "--config", e.config, "clear-cache", "")); got != "" {
		t.Errorf("after clear-cache = %q", got)
	}
	notContains(t, join(complete("hh", "sync", "--")), "--background")
}

// Every subcommand in the usage text needs a decision in __complete: a
// subcommand missing here would silently offer Host names.
func TestCompleteHasARuleForEverySubcommandInUsage(t *testing.T) {
	t.Parallel()
	e := seedCompletionEnv(t)
	want := map[string]string{
		"sync":        "inv inv2",
		"search":      "db1 web1 web1.corp.example.com",
		"connect":     "db1 web1 web1.corp.example.com",
		"sources":     "",
		"clear-cache": "",
		"completion":  "",
	}
	subs := usageSubcommands(e.run("--help").stdout)
	if len(subs) < 5 {
		t.Fatalf("parsed too little from usage: %v", subs)
	}
	for _, sub := range subs {
		exp, ok := want[sub]
		if !ok {
			t.Errorf("subcommand %q is in the usage text: decide what __complete offers after it, then add it here", sub)
			continue
		}
		if got := strings.Join(lines(e.runC("__complete", sub, "").stdout), " "); got != exp {
			t.Errorf("__complete %s -> %q, want %q", sub, got, exp)
		}
	}
}

func readCacheFiles(t *testing.T, e *env) string {
	t.Helper()
	var b strings.Builder
	for _, f := range e.cacheFiles()[:2] { // cache.db and its WAL; the SHM is scratch
		data, err := os.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s:%x\n", filepath.Base(f), data)
	}
	return b.String()
}

// Completion must not write to the Cache, even when a Sync would rebuild the
// merged Hosts because they were stored under another layout.
func TestCompleteDoesNotWriteToTheCache(t *testing.T) {
	t.Parallel()
	e := seedCompletionEnv(t)
	db, err := sql.Open("sqlite", "file:"+filepath.Join(e.root, "xdg-cache", "hh", "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE meta SET value='stale' WHERE key='hosts_layout'`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	before := readCacheFiles(t, e)
	for _, words := range [][]string{{""}, {"sync", ""}, {"connect", "web"}} {
		if r := e.runC(append([]string{"__complete"}, words...)...); r.code != 0 || r.stderr != "" {
			t.Fatalf("%v: %+v", words, r)
		}
	}
	if after := readCacheFiles(t, e); after != before {
		t.Error("__complete changed the Cache files")
	}
}

// Drives the real zsh script against the real binary. compdef and compadd are
// stubbed, because they only exist inside a live completion widget; the stub
// prints what the script would have offered.
func TestZshCompletionScriptOffersNamesFromTheCache(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not installed")
	}
	e := seedCompletionEnv(t)
	script := e.writeFile("hh.zsh", e.run("completion", "zsh").stdout)
	complete := func(words ...string) []string {
		t.Helper()
		quoted := make([]string, len(words))
		for i, w := range words {
			quoted[i] = fmt.Sprintf("%q", w)
		}
		cmd := exec.Command("zsh", "-fc", fmt.Sprintf(
			`compdef() { : }
compadd() { if [[ $1 == -a ]]; then print -rl -- ${(P)2}; else print -rl -- "$@"; fi }
source %q
words=(%s); CURRENT=${#words}; _hh`,
			script, strings.Join(quoted, " ")))
		cmd.Env = []string{
			"HOME=" + e.root,
			"PATH=" + filepath.Dir(binPath) + ":" + os.Getenv("PATH"),
			"XDG_CACHE_HOME=" + filepath.Join(e.root, "xdg-cache"),
			"XDG_STATE_HOME=" + filepath.Join(e.root, "xdg-state"),
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", words, err, out)
		}
		return lines(string(out))
	}
	join := func(l []string) string { return strings.Join(l, " ") }

	if got := join(complete("hh", "--config", e.config, "sync", "")); got != "inv inv2" {
		t.Errorf("sync sources = %q", got)
	}
	if got := join(complete("hh", "--config", e.config, "connect", "web1")); got != "web1 web1.corp.example.com" {
		t.Errorf("connect hosts = %q", got) // zsh narrows by prefix itself, so the cur word is only a hint
	}
	got := join(complete("hh", "--config", e.config, ""))
	for _, want := range []string{"sync", "clear-cache", "completion", "db1", "web1"} {
		contains(t, got, want)
	}
	if got := join(complete("hh", "--config", e.config, "clear-cache", "")); got != "" {
		t.Errorf("after clear-cache = %q", got)
	}
	if got := join(complete("hh", "sync", "-")); got != "--config" {
		t.Errorf("sync flags = %q", got)
	}
}
