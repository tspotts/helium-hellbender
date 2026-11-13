package cli

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
	"github.com/tspotts/helium-hellbender/internal/picker"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// The hidden __highlights command is how scripts/demo learns the style list and
// which styles are animated, so the scripts keep no list of their own.
func TestHighlightsListsEveryStyleWithItsMotion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"__highlights"}, &out, &errOut, buildinfo.Collect("test", "", "", nil)); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	names := settings.HighlightNames()
	if len(lines) != len(names) {
		t.Fatalf("%d lines, want one per style (%d):\n%s", len(lines), len(names), out.String())
	}
	for i, name := range names {
		if !strings.HasPrefix(lines[i], name+" ") {
			t.Errorf("line %d = %q, want style %q", i, lines[i], name)
		}
	}
	for _, want := range []string{"underline static", "ember static"} {
		found := false
		for _, l := range lines {
			found = found || l == want
		}
		if !found {
			t.Errorf("no line %q in:\n%s", want, out.String())
		}
	}
}

// An animated style's line ends with the seconds its clip plays, which
// scripts/demo/run.sh turns into the hold of the clip; a static style has none.
func TestHighlightsGivesEveryAnimatedStyleItsClipSeconds(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"__highlights"}, &out, &errOut, buildinfo.Collect("test", "", "", nil)); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) == 2 && f[1] == "static":
		case len(f) == 3 && f[1] == "animated":
			secs, err := strconv.ParseFloat(f[2], 64)
			if err != nil || secs < picker.ClipFloorSeconds {
				t.Errorf("line %q: seconds %q, want a number of at least %.0f", l, f[2], picker.ClipFloorSeconds)
			}
			seen[f[0]] = true
		default:
			t.Errorf("line %q, want \"NAME static\" or \"NAME animated SECONDS\"", l)
		}
	}
	for _, name := range []string{"shimmer", "cursor", "melt"} {
		if !seen[name] {
			t.Errorf("no animated line for %q in:\n%s", name, out.String())
		}
	}
}
