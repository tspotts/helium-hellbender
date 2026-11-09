package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/tspotts/helium-hellbender/internal/buildinfo"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// progressRun syncs an inventory Source of two files and returns what Run
// wrote to stdout and stderr.
func progressRun(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	a, b := filepath.Join(root, "a.ini"), filepath.Join(root, "b.ini")
	for f, body := range map[string]string{a: "web1\nweb2\n", b: "db1\n"} {
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := filepath.Join(root, "config.toml")
	conf := "[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + a + "\", \"" + b + "\"]\n" +
		// Templates that fill for every host: the summary must carry no
		// "matched nothing" warnings.
		"host_name = '{{ .name }}'\nkeys = []\ntile = ''\n"
	if err := os.WriteFile(cfg, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	var so, se bytes.Buffer
	code = Run(append([]string{"--config", cfg}, args...), &so, &se, buildinfo.Collect("test", "", "", nil))
	return so.String(), se.String(), code
}

func TestSyncOnTTYLogsEachScopeAndEndsOnAFullBar(t *testing.T) {
	withTTY(t, true)
	so, se, code := progressRun(t, "sync")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, se)
	}
	for _, want := range []string{"✓ inv", "a.ini", "2 hosts", "b.ini", "1 hosts", "2/2", "100%"} {
		if !strings.Contains(se, want) {
			t.Errorf("stderr lacks %q:\n%q", want, se)
		}
	}
	if !strings.Contains(so, "inv: ok (2 scopes, 3 hosts") {
		t.Errorf("the report line must still go to stdout, got %q", so)
	}
	if strings.Contains(so, "✓") {
		t.Errorf("progress must stay off stdout, got %q", so)
	}
}

func TestSyncWithoutTTYPrintsNoProgress(t *testing.T) {
	withTTY(t, false)
	_, se, _ := progressRun(t, "sync")
	if se != "" {
		t.Errorf("no TTY must be silent on stderr, got %q", se)
	}
}

func TestBackgroundSyncPrintsNoProgress(t *testing.T) {
	withTTY(t, true)
	_, se, _ := progressRun(t, "sync", "--background")
	if strings.Contains(se, "✓") || strings.Contains(se, "%") {
		t.Errorf("--background must not draw progress, got %q", se)
	}
}

func TestSyncSummaryOnTTYShowsEachSourcesRuntime(t *testing.T) {
	withTTY(t, true)
	so, _, _ := progressRun(t, "sync")
	re := regexp.MustCompile(`inv: ok \(2 scopes, 3 hosts, (<1ms|\d+(\.\d+)?(ms|s))\)`)
	if !re.MatchString(so) {
		t.Errorf("summary line lacks the runtime, got %q", so)
	}
}

func TestSyncSummaryWithoutTTYHasNoRuntime(t *testing.T) {
	withTTY(t, false)
	so, _, _ := progressRun(t, "sync")
	if so != "inv: ok (2 scopes, 3 hosts)\n" {
		t.Errorf("piped summary must stay stable for scripts, got %q", so)
	}
}

func TestSyncOnTTYEndsWithATotalRuntimeLine(t *testing.T) {
	withTTY(t, true)
	so, _, _ := progressRun(t, "sync")
	lines := strings.Split(strings.TrimSuffix(so, "\n"), "\n")
	if last := lines[len(lines)-1]; !regexp.MustCompile(`^total: (<1ms|\d+(\.\d+)?(ms|s))$`).MatchString(last) {
		t.Errorf("last stdout line = %q, want a total runtime", last)
	}
}

func TestSyncWithoutTTYHasNoTotalLine(t *testing.T) {
	withTTY(t, false)
	so, _, _ := progressRun(t, "sync")
	if strings.Contains(so, "total") {
		t.Errorf("piped output must not gain a total line, got %q", so)
	}
}

func TestProgressBarShowsElapsedTimeAndTicksWithoutEvents(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	clock := start
	var buf bytes.Buffer
	p := newSyncProgress(&buf, func() time.Time { return clock })
	p.update(model.Progress{Source: "chef", Planned: 1})
	if !strings.Contains(buf.String(), "0/1") || strings.Contains(buf.String(), "3s") {
		t.Fatalf("first draw = %q", buf.String())
	}
	buf.Reset()
	clock = start.Add(3 * time.Second)
	p.tick()
	if !strings.Contains(buf.String(), "3s") || !strings.Contains(buf.String(), "0/1") {
		t.Errorf("a tick must redraw the bar with the elapsed time, got %q", buf.String())
	}
}

// sgr matches a colour or text-attribute escape; the bar's own cursor
// escapes (\r, ESC[K) are not styling.
var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

// A writer that is not a colour terminal gets plain text, whatever the
// environment asks for.
func TestProgressDrawsNoStylingOnAWriterThatIsNotAColourTerminal(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CLICOLOR_FORCE", "")
	var buf bytes.Buffer
	p := newSyncProgress(&buf, func() time.Time { return time.Unix(1_700_000_000, 0) })
	p.update(model.Progress{Source: "chef", Planned: 1})
	p.update(model.Progress{Source: "chef", Scope: model.ScopeResult{Scope: "prod", Status: model.StatusFailed, Err: "boom"}})
	if got := sgr.FindAllString(buf.String(), -1); len(got) != 0 {
		t.Errorf("styling escapes %q in %q", got, buf.String())
	}
}

// Render emits full colour; the progress downsamples it to its writer's profile.
func TestProgressStylesForTheProfileOfItsWriter(t *testing.T) {
	for _, c := range []struct {
		profile colorprofile.Profile
		styled  bool
	}{
		{colorprofile.TrueColor, true},
		{colorprofile.ANSI, true},
		{colorprofile.NoTTY, false},
	} {
		t.Run(c.profile.String(), func(t *testing.T) {
			var buf bytes.Buffer
			p := newSyncProgress(&buf, func() time.Time { return time.Unix(1_700_000_000, 0) })
			p.profile = c.profile
			p.update(model.Progress{Source: "chef", Scope: model.ScopeResult{Scope: "prod", Status: model.StatusOK}})
			if got := sgr.MatchString(buf.String()); got != c.styled {
				t.Errorf("styled = %v, want %v in %q", got, c.styled, buf.String())
			}
		})
	}
}
