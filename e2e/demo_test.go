package e2e

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// teaserHost is the Host the README teaser connects to: the first match of
// the Query "web prod" in the generated demo fleet.
const teaserHost = "web-01.prod.example.com"

// demoFakeBin builds a demo fake server (scripts/demo/NAME: chef, gcp or
// relbase) once for the whole run; env.sh would build it itself, but under the
// tests' fake HOME it has no Go cache.
var (
	demoFakeMu    sync.Mutex
	demoFakePaths = map[string]string{}
)

func demoFakeBin(t *testing.T, name string) string {
	t.Helper()
	demoFakeMu.Lock()
	defer demoFakeMu.Unlock()
	if p, ok := demoFakePaths[name]; ok {
		return p
	}
	dir, err := os.MkdirTemp("", "hh-demo"+name)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "demo"+name)
	if out, err := exec.Command("go", "build", "-o", p, "../scripts/demo/"+name).CombinedOutput(); err != nil {
		t.Fatal(fmt.Errorf("%w\n%s", err, out))
	}
	demoFakePaths[name] = p
	return p
}

func demoChefBin(t *testing.T) string { return demoFakeBin(t, "chef") }

// demoShell runs script in sh with the demo environment of scripts/demo/env.sh
// loaded (the same `eval` the demo runner uses), and returns its output.
func demoShell(t *testing.T, script string, extraEnv ...string) (string, int) {
	t.Helper()
	return demoShellIn(t, t.TempDir(), script, extraEnv...)
}

// demoShellIn is demoShell with the demo environment built in dir.
func demoShellIn(t *testing.T, dir, script string, extraEnv ...string) (string, int) {
	t.Helper()
	root := repoRoot(t)
	cmd := exec.Command("sh", "-c", `eval "$("$ROOT/scripts/demo/env.sh" "$DIR" "$HH")" && `+script)
	cmd.Env = append([]string{
		"ROOT=" + root, "DIR=" + dir, "HH=" + binPath, "HH_DEMOS=1",
		"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent-real-home",
		"DEMO_CHEF_BIN=" + demoChefBin(t),
		"DEMO_GCP_BIN=" + demoFakeBin(t, "gcp"),
		"DEMO_RELBASE_BIN=" + demoFakeBin(t, "relbase"),
	}, extraEnv...)
	out, err := cmd.CombinedOutput()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func TestDemoEnvSyncsGeneratedFleetOffline(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `hh search --json ''`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var hosts []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(out), &hosts); err != nil {
		t.Fatalf("search --json: %v\n%s", err, out)
	}
	if len(hosts) < 28 || len(hosts) > 48 {
		t.Errorf("fleet has %d hosts, want 28 to 48", len(hosts))
	}
	// Both Sources contributed, so Source tiles have something to show.
	srcs, code := demoShell(t, `hh sources`)
	if code != 0 {
		t.Fatalf("sources exit %d:\n%s", code, srcs)
	}
	contains(t, srcs, "chef")
	contains(t, srcs, "ansible")
}

func TestDemoEnvNeverTouchesRealConfig(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `printf '%s\n' "$HOME" "$HH_CONFIG"`)
	if code != 0 {
		t.Fatal(out)
	}
	lines := strings.Fields(out)
	if len(lines) != 2 || strings.Contains(lines[0], "nonexistent-real-home") || !strings.HasPrefix(lines[1], lines[0]) {
		t.Errorf("HOME and config not inside the demo dir:\n%s", out)
	}
}

func TestDemoFakeSSHReceivesTeaserHost(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "ssh.log")
	out, code := demoShell(t, `hh 10.10.0.11`, "DEMO_SSH_LOG="+log)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	// The fake ssh prints a short connection banner and exits.
	contains(t, out, "Connected to "+teaserHost)
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != teaserHost+"\n" {
		t.Errorf("fake ssh argv = %q, want %q", got, teaserHost+"\n")
	}
}

func TestDemoTeaserQueryNarrowsToTeaserHostFirst(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `hh search 'web prod'`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 || len(lines) > 6 {
		t.Errorf("web prod matched %d lines, want a short list:\n%s", len(lines), out)
	}
	if !strings.Contains(lines[0], teaserHost) && !strings.Contains(lines[1], teaserHost) {
		t.Errorf("%s is not first:\n%s", teaserHost, out)
	}
}

func TestJustDemosFailsClearlyWithoutVHS(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("just", "demos")
	cmd.Dir = repoRoot(t)
	cmd.Env = append(os.Environ(), "VHS=no-such-vhs-binary")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("just demos succeeded without vhs:\n%s", out)
	}
	contains(t, string(out), "vhs not found")
	contains(t, string(out), "brew install vhs")
}

func TestJustDemosIsOutsideCheckAndCross(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"check", "cross"} {
		cmd := exec.Command("just", "--dry-run", target)
		cmd.Dir = repoRoot(t)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("just --dry-run %s: %v\n%s", target, err, out)
		}
		notContains(t, string(out), "vhs")
		notContains(t, string(out), "demo/run.sh")
	}
}

// Demo tapes live beside their GIFs and share one settings file; a tape that
// sets its own theme or font would be a copy that drifts.
func TestDemoTapesShareSettingsAndSitNextToGIFs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	tapes, err := filepath.Glob(filepath.Join(root, "docs/assets/demos/*.tape"))
	if err != nil || len(tapes) == 0 {
		t.Fatalf("no tapes under docs/assets/demos: %v", err)
	}
	for _, tape := range tapes {
		b, err := os.ReadFile(tape)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(tape)
		src := string(b)
		contains(t, src, "Source scripts/demo/settings.tape")
		contains(t, src, "Source scripts/demo/prelude.tape")
		for _, own := range []string{"Set Theme", "Set FontSize", "Set Framerate", "Set FontFamily"} {
			if strings.Contains(src, own) {
				t.Errorf("%s sets %q itself; it belongs in scripts/demo/settings.tape", name, own)
			}
		}
		gif := strings.TrimSuffix(name, ".tape") + ".gif"
		contains(t, src, "Output docs/assets/demos/"+gif)
	}
}

// The demos are paced for a viewer: typing is slower than the 90ms it once
// was, and the highlight gallery, which must match a real terminal, keeps its
// own explicit typing speed.
func TestDemoSettingsAreSlowAndTheGalleryStaysAtRealSpeed(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "scripts/demo/settings.tape"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(b), "Set TypingSpeed 200ms")
	contains(t, string(b), "Set PlaybackSpeed 1\n")
	g, err := os.ReadFile(filepath.Join(root, "scripts/demo/highlight.tape.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	// The gallery types the flag instead of showing a rewritten config.
	contains(t, string(g), `--picker-highlight @STYLE@"`)
	notContains(t, string(g), "HH_CONFIG")
	notContains(t, string(g), "TypingSpeed")
	notContains(t, string(g), "PlaybackSpeed")
}

// Each new demo is a tape that shows its flags or config as typed commands,
// whose GIF is small and linked from the docs.
func TestNewDemosShowTheirCommandsAndAreLinkedFromDocs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	cases := []struct {
		name  string
		typed []string
		docs  []string
	}{
		{"flag_overrides", []string{"cat $HH_CONFIG", "hh --picker-layout side-by-side --tile-flow columns", "--picker-highlight shuriken"}, []string{"docs/configuration.md", "docs/usage.md"}},
		{"sync_progress", []string{"hh sync"}, []string{"docs/usage.md"}},
		{"stale_warning", []string{"--stale-after=1s search", "--stale-after=1s --no-warn-stale search"}, []string{"docs/configuration.md"}},
		{"exclude_hosts", []string{"hh --config $HOME/excluding.toml sync", "exclude_hosts"}, []string{"docs/configuration.md"}},
		{"address_preference", []string{"hh web-01.prod", "hh --address-preference internal web-01.prod"}, []string{"docs/configuration.md", "docs/usage.md"}},
	}
	for _, c := range cases {
		b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos", c.name+".tape"))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range c.typed {
			if !strings.Contains(string(b), s) {
				t.Errorf("%s.tape does not show %q", c.name, s)
			}
		}
		checkDemoGIF(t, c.name+".gif", c.docs...)
	}
}

// sync_progress needs a Sync that takes long enough to show the bar, so the
// demo's Chef server can be told to wait; unset, it answers at once.
func TestDemoChefServerWaitsForDemoChefDelay(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `time -p env DEMO_CHEF_DELAY=1 hh sync chef >/dev/null`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	// At least a second; a loaded machine may take longer.
	if !regexp.MustCompile(`real [1-9]`).MatchString(out) {
		t.Errorf("hh sync chef with DEMO_CHEF_DELAY=1 took %q, want about a second", out)
	}
	fast, code := demoShell(t, `time -p hh sync chef >/dev/null`)
	if code != 0 || !regexp.MustCompile(`real 0\.`).MatchString(fast) {
		t.Errorf("hh sync chef without the delay: exit %d, %q, want under a second", code, fast)
	}
	tape, err := os.ReadFile(filepath.Join(repoRoot(t), "docs/assets/demos/sync_progress.tape"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(tape), "DEMO_CHEF_DELAY=")
	notContains(t, string(tape), "KNIFE")
}

// The demo Source reaches the demo server through the real keys: a verified
// TLS URL with the organization, and the generated certificate as ssl_ca_file.
func TestDemoConfigReachesChefOverVerifiedTLS(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `cat "$HH_CONFIG"`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{`client_name = `, `client_key = `, `ssl_ca_file = `} {
		contains(t, out, want)
	}
	if !regexp.MustCompile(`chef_server_url = "https://127\.0\.0\.1:\d+/organizations/\w+"`).MatchString(out) {
		t.Errorf("config has no loopback https chef_server_url with an organization:\n%s", out)
	}
	notContains(t, out, "knife")
}

// The demo Chef server runs only as long as the demo environment: removing
// the directory env.sh built stops it.
func TestDemoChefServerStopsWhenItsDirIsGone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	out, code := demoShellIn(t, dir, `echo "$DEMO_CHEF_PID"`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		t.Fatalf("DEMO_CHEF_PID = %q", out)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("demo Chef server %d is not running after env.sh: %v", pid, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("demo Chef server %d still running 5s after its directory was removed", pid)
}

// exclude_hosts.tape changes the chef Source's Scope, so it must not do that
// to the Cache the other demos read.
func TestExcludeHostsDemoUsesAPrivateCache(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "docs/assets/demos/exclude_hosts.tape"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(b), "export XDG_CACHE_HOME=")
}

// demoGIFMaxBytes is the size cap on a demo GIF, the same as run.sh's
// DEMO_MAX_BYTES default.
const demoGIFMaxBytes = 1_500_000

// checkDemoGIF checks that docs/assets/demos/name exists, is under the size
// cap, and is referenced by every file in docs (paths relative to the repo
// root). The cap is vacuous on a pointer-only checkout, where the file is a
// tiny LFS pointer; `just demos` enforces it on the real recording. Do not
// read the file's bytes here.
func checkDemoGIF(t *testing.T, name string, docs ...string) {
	t.Helper()
	root := repoRoot(t)
	fi, err := os.Stat(filepath.Join(root, "docs/assets/demos", name))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() > demoGIFMaxBytes {
		t.Errorf("%s is %d bytes, want under about 1.5 MB", name, fi.Size())
	}
	for _, doc := range docs {
		b, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			t.Fatal(err)
		}
		contains(t, string(b), "assets/demos/"+name)
	}
}

func TestTeaserGIFIsCommittedSmallAndEmbeddedInREADME(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	checkDemoGIF(t, "teaser.gif", "README.md")
	tape, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/teaser.tape"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(tape), "Type \"web prod\"")
	contains(t, string(tape), "Enter")
}

// The empty-choices demo types the Query "prod platform_version:" three times.
// For it to show an Empty Choice, one platform_version value must exist in the
// fleet yet be carried by no Host the rest of the Query keeps.
func TestDemoFleetHasEmptyChoiceForEmptyChoicesQuery(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"22.04", "20.04"} {
		out, code := demoShell(t, `hh search 'prod platform_version:`+v+`'`)
		if code != 0 {
			t.Errorf("prod platform_version:%s matched nothing (exit %d):\n%s", v, code, out)
		}
	}
	out, code := demoShell(t, `hh search 'platform_version:18.04'`)
	if code != 0 {
		t.Fatalf("no Host has platform_version 18.04 (exit %d):\n%s", code, out)
	}
	if out, code := demoShell(t, `hh search 'prod platform_version:18.04'`); code == 0 {
		t.Errorf("18.04 is not an Empty Choice under 'prod':\n%s", out)
	}
}

// The Query `app canary:` has one choice, canary:true, and no Host `app` keeps
// has it, so under "hide" every choice is empty and the box does not open.
func TestDemoFleetHasAQueryWhoseEveryChoiceIsEmpty(t *testing.T) {
	t.Parallel()
	if out, code := demoShell(t, `hh search 'canary:true'`); code != 0 {
		t.Fatalf("no Host has canary=true (exit %d):\n%s", code, out)
	}
	if out, code := demoShell(t, `hh search 'app canary:true'`); code == 0 {
		t.Errorf("canary:true is not an Empty Choice under 'app':\n%s", out)
	}
}

// The picker_layout demos widen the terminal past the 100-column threshold
// that "auto" switches at, all three to the same size so they compare fairly.
func TestPickerLayoutDemosShareAWideTerminal(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	shared, err := os.ReadFile(filepath.Join(root, "scripts/demo/settings.tape"))
	if err != nil {
		t.Fatal(err)
	}
	sharedW := setWidth(t, string(shared))
	var width, height int
	for _, v := range []string{"stacked", "side-by-side", "auto"} {
		b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/picker_layout_"+v+".tape"))
		if err != nil {
			t.Fatal(err)
		}
		tape := string(b)
		// 100 columns at the shared 16pt font is well under 1000px wide plus
		// padding, so the tape must set its own width above the shared one.
		w, h := setWidth(t, tape), setSize(t, tape, "Height")
		if w <= sharedW {
			t.Errorf("%s: width %d is not wider than the shared %d", v, w, sharedW)
		}
		if width != 0 && (w != width || h != height) {
			t.Errorf("%s: terminal is %dx%d, the others %dx%d", v, w, h, width, height)
		}
		width, height = w, h
		// vhs reads Set as a setting only before the first typing command, and
		// the prelude types, so the size must come before the prelude Source.
		prelude := strings.Index(tape, "Source scripts/demo/prelude.tape")
		if strings.Index(tape, "Set Width") > prelude || strings.Index(tape, "Set Height") > prelude {
			t.Errorf("%s: Set Width or Height comes after the prelude and vhs would ignore it", v)
		}
		// auto is made to cross the threshold while the Picker is open.
		if v == "auto" {
			contains(t, tape, "stty cols")
		} else {
			notContains(t, tape, "stty cols")
		}
	}
}

// Under hide, a Query whose every choice is empty follows the one the other
// values show, so the demo shows the box not opening; dim and keep do not.
func TestEmptyChoicesHideDemoAlsoTypesTheEveryChoiceEmptyQuery(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, v := range []string{"dim", "hide", "keep"} {
		b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/picker_empty_choices_"+v+".tape"))
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		first := strings.Index(src, `Type "prod platform_version:"`)
		if first < 0 {
			t.Errorf("%s: tape never types the Query `prod platform_version:`", v)
		}
		every := strings.Index(src, `Type "app canary:"`)
		if v == "hide" && every < first {
			t.Errorf("hide: tape does not type `app canary:` after `prod platform_version:` (%d, %d)", first, every)
		}
		if v != "hide" && every >= 0 {
			t.Errorf("%s: tape types `app canary:`, which only hide needs", v)
		}
	}
}

func setWidth(t *testing.T, tape string) int { return setSize(t, tape, "Width") }

// setSize returns the last `Set <dim> N` in tape (dim is Width or Height).
func setSize(t *testing.T, tape, dim string) int {
	t.Helper()
	w := 0
	for _, l := range strings.Split(tape, "\n") {
		if f := strings.Fields(l); len(f) == 3 && f[0] == "Set" && f[1] == dim {
			n, err := strconv.Atoi(f[2])
			if err != nil {
				t.Fatal(err)
			}
			w = n
		}
	}
	if w == 0 {
		t.Fatalf("no Set %s", dim)
	}
	return w
}

// The picker_autocomplete demo is the Completion section's picture: both
// settings are shown on screen, the narrowing Term comes before the key whose
// counts change, and the GIF is small and linked from both docs.
func TestCompletionDemoShowsBothSettingsAndIsLinkedFromDocs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	tape, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/picker_autocomplete.tape"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(tape)
	contains(t, src, `Type "hh --picker-autocomplete"`)
	contains(t, src, `Type "hh --no-picker-autocomplete"`)
	notContains(t, src, "picker_autocomplete = ")
	// Narrowing Term typed before the key being completed, and Tab pressed.
	contains(t, src, `Type "policy_group:prod region:"`)
	contains(t, src, "Tab\n")

	// vhs ignores Set after the prelude, which types.
	if strings.Index(src, "Set Height") > strings.Index(src, "Source scripts/demo/prelude.tape") {
		t.Error("Set Height comes after the prelude and vhs would ignore it")
	}
	checkDemoGIF(t, "picker_autocomplete.gif", "docs/ui.md", "docs/configuration.md")
}
