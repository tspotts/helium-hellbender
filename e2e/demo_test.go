package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// teaserHost is the Host the README teaser connects to: the first match of
// the Query "web prod" in the generated demo fleet.
const teaserHost = "web-01.prod.example.com"

// demoShell runs script in sh with the demo environment of scripts/demo/env.sh
// loaded (the same `eval` the demo runner uses), and returns its output.
func demoShell(t *testing.T, script string, extraEnv ...string) (string, int) {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	cmd := exec.Command("sh", "-c", `eval "$("$ROOT/scripts/demo/env.sh" "$DIR" "$HH")" && `+script)
	cmd.Env = append([]string{
		"ROOT=" + root, "DIR=" + dir, "HH=" + binPath,
		"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent-real-home",
	}, extraEnv...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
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
	if len(hosts) < 28 || len(hosts) > 40 {
		t.Errorf("fleet has %d hosts, want about 30", len(hosts))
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

func TestMakeDemosFailsClearlyWithoutVHS(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("make", "demos", "VHS=no-such-vhs-binary")
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("make demos succeeded without vhs:\n%s", out)
	}
	contains(t, string(out), "vhs not found")
	contains(t, string(out), "brew install vhs")
}

func TestMakeDemosIsOutsideCheckAndCross(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"check", "cross"} {
		cmd := exec.Command("make", "-n", target)
		cmd.Dir = repoRoot(t)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("make -n %s: %v\n%s", target, err, out)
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
		{"address_preference", []string{"hh web-01.prod", "hh --address-preference ansible_host web-01.prod"}, []string{"docs/configuration.md", "docs/usage.md"}},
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
// demo's fake knife can be told to wait; unset, it answers at once.
func TestDemoFakeKnifeWaitsForDemoKnifeDelay(t *testing.T) {
	t.Parallel()
	out, code := demoShell(t, `time -p env DEMO_KNIFE_DELAY=1 knife search node '*:*' >/dev/null`)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	// At least a second; a loaded machine may take longer.
	if !regexp.MustCompile(`real [1-9]`).MatchString(out) {
		t.Errorf("knife with DEMO_KNIFE_DELAY=1 took %q, want about a second", out)
	}
	tape, err := os.ReadFile(filepath.Join(repoRoot(t), "docs/assets/demos/sync_progress.tape"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(tape), "DEMO_KNIFE_DELAY=")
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
// tiny LFS pointer; `make demos` enforces it on the real recording. Do not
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

func TestEmptyChoicesDemoShowsEachValueAndIsDocumented(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	tape, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/picker_empty_choices.tape"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(tape)
	for _, v := range []string{"dim", "hide", "keep"} {
		contains(t, src, `Type "hh --picker-empty-choices `+v+`"`)
	}
	notContains(t, src, "picker_empty_choices = ")
	if n := strings.Count(src, `Type "prod platform_version:"`); n != 3 {
		t.Errorf("tape types the Query %d times, want once per value (3)", n)
	}
	// Under hide, a Query whose every choice is empty must follow the flag, so
	// the demo shows the box not opening.
	hide := strings.Index(src, `--picker-empty-choices hide`)
	keep := strings.Index(src, `--picker-empty-choices keep`)
	every := strings.Index(src, `Type "app canary:"`)
	if every < hide || every > keep {
		t.Errorf("tape does not type the every-choice-empty Query `app canary:` under hide (hide %d, query %d, keep %d)", hide, every, keep)
	}
	checkDemoGIF(t, "picker_empty_choices.gif", "docs/ui.md", "docs/configuration.md")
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

// The empty-choices GIF is embedded beside the value table in docs/ui.md: the
// table's last row is followed by the image.
func TestEmptyChoicesDemoSitsBesideTheValueTableInUIDoc(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "docs/ui.md"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(b), "| `\"keep\"` | Shown like any other choice. |\n\n![")
	contains(t, string(b), "](assets/demos/picker_empty_choices.gif)")
}

// The picker_layout demo runs each value as a --picker-layout flag, widens
// the terminal past the 100-column threshold that "auto" switches at, and the
// GIF is embedded in the UI doc but only linked from the configuration doc.
func TestPickerLayoutDemoShowsEachValueOnAWideTerminal(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos/picker_layout.tape"))
	if err != nil {
		t.Fatal(err)
	}
	tape := string(b)
	last := -1
	for _, v := range []string{"stacked", "side-by-side", "auto"} {
		cmd := `Type "hh --picker-layout ` + v + ` web prod"`
		at := strings.Index(tape, cmd)
		if at < 0 {
			t.Fatalf("tape never types %s", cmd)
		}
		if at < last {
			t.Errorf("%s is out of order (want stacked, side-by-side, auto)", cmd)
		}
		last = at
	}
	notContains(t, tape, "picker_layout = ")
	// 100 columns at the shared 16pt font is well under 1000px wide plus
	// padding, so the tape must set its own width above the shared one.
	shared, err := os.ReadFile(filepath.Join(root, "scripts/demo/settings.tape"))
	if err != nil {
		t.Fatal(err)
	}
	sharedW := setWidth(t, string(shared))
	if w := setWidth(t, tape); w <= sharedW {
		t.Errorf("tape width %d is not wider than the shared %d", w, sharedW)
	}
	// vhs reads Set as a setting only before the first typing command, and the
	// prelude types, so the width must come before the prelude Source.
	if strings.Index(tape, "Set Width") > strings.Index(tape, "Source scripts/demo/prelude.tape") {
		t.Error("Set Width comes after the prelude and vhs would ignore it")
	}
	// auto is made to cross the threshold while the Picker is open.
	contains(t, tape, "stty cols")
}

func setWidth(t *testing.T, tape string) int {
	t.Helper()
	w := 0
	for _, l := range strings.Split(tape, "\n") {
		if f := strings.Fields(l); len(f) == 3 && f[0] == "Set" && f[1] == "Width" {
			n, err := strconv.Atoi(f[2])
			if err != nil {
				t.Fatal(err)
			}
			w = n
		}
	}
	if w == 0 {
		t.Fatal("no Set Width")
	}
	return w
}

func TestPickerLayoutGIFIsSmallEmbeddedInUIDocAndLinkedFromConfigDoc(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	checkDemoGIF(t, "picker_layout.gif", "docs/ui.md", "docs/configuration.md")
	ui, err := os.ReadFile(filepath.Join(root, "docs/ui.md"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(ui), "![")
	cfg, err := os.ReadFile(filepath.Join(root, "docs/configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(cfg), "](assets/demos/picker_layout.gif)")
	notContains(t, string(cfg), "![")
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
