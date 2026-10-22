package cli

import (
	"bytes"
	"strings"
	"testing"
)

// The hidden __highlights command is how scripts/demo learns the style list and
// which styles are animated, so the scripts keep no list of their own.
func TestHighlightsListsEveryStyleWithItsMotion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"__highlights"}, &out, &errOut, "test"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 37 {
		t.Fatalf("%d lines, want 37:\n%s", len(lines), out.String())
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
