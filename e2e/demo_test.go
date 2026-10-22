package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

func TestTeaserGIFIsCommittedSmallAndEmbeddedInREADME(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	gif := filepath.Join(root, "docs/assets/demos/teaser.gif")
	fi, err := os.Stat(gif)
	if err != nil {
		t.Fatal(err)
	}
	// A pointer-only checkout passes too: the pointer is tiny.
	if fi.Size() > 1_500_000 {
		t.Errorf("teaser.gif is %d bytes, want under about 1.5 MB", fi.Size())
	}
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(readme), "docs/assets/demos/teaser.gif")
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
		contains(t, src, `picker_empty_choices = \"`+v+`\"`)
	}
	if n := strings.Count(src, `Type "prod platform_version:"`); n != 3 {
		t.Errorf("tape types the Query %d times, want once per value (3)", n)
	}
	fi, err := os.Stat(filepath.Join(root, "docs/assets/demos/picker_empty_choices.gif"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() > 1_500_000 {
		t.Errorf("GIF is %d bytes, want under about 1.5 MB", fi.Size())
	}
	for _, doc := range []string{"docs/ui.md", "docs/configuration.md"} {
		b, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			t.Fatal(err)
		}
		contains(t, string(b), "assets/demos/picker_empty_choices.gif")
	}
}
