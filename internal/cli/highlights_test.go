package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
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
	for _, want := range []string{"underline static", "ember static", "shimmer animated", "cursor animated"} {
		found := false
		for _, l := range lines {
			found = found || l == want
		}
		if !found {
			t.Errorf("no line %q in:\n%s", want, out.String())
		}
	}
}
