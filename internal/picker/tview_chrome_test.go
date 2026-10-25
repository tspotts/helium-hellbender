package picker

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// lines is the screen split into rows.
func (s *tviewSession) lines() []string { return strings.Split(s.screen(), "\n") }

func goldenChrome(s *tviewSession, what string, w, h int) string {
	return "# Golden frame of the tview Picker's " + what + ", generated from our own screen, not a recording of an external tool.\n" +
		"# Rune grid, then the runs of cells with reverse, bold or underline set. Regenerate: go test ./internal/picker -run Golden -update\n" +
		fmt.Sprintf("== rune grid %dx%d ==\n", w, h) + s.screen() + "\n== reverse, bold and underline runs ==\n" + s.styled()
}

// unknownKeyHintFor is the hint func the CLI installs, over hs.
func unknownKeyHintFor(hs []model.Host, q string) string {
	for _, u := range search.UnknownKeys(hs, search.Parse(q)) {
		return "unknown key " + u.Key
	}
	return ""
}

func TestTviewKeyHintsAreTheLastLineAndAdvertiseHelpWhereQuestionMarkWorks(t *testing.T) {
	s := startTview(t, tviewModel(""), 100, 14)
	last := func() string { return s.lines()[13] }
	if got := last(); got != "enter: connect  esc: cancel  ?: help" {
		t.Errorf("Key hints = %q", got)
	}
	checkGolden(t, "tview-key-hints.txt", goldenChrome(s, "Key hints line", 100, 14))
	s.typeText("w")
	s.waitFor("the hint to change", func(string) bool { return strings.HasSuffix(last(), "F1: help") })
	if strings.Contains(s.screen(), "?: help") {
		t.Errorf("?: help hinted though ? would be typed:\n%s", s.screen())
	}
}

func TestTviewFooterWarnsAboveTheKeyHintsAndIsAbsentWithNothingToWarnAbout(t *testing.T) {
	m := tviewModel("")
	m.Footer = "2 scopes are stale: [gcp-prod] chef"
	s := startTview(t, m, 100, 14)
	lines := s.lines()
	if lines[12] != "2 scopes are stale: [gcp-prod] chef" || !strings.HasPrefix(lines[13], "enter: connect") {
		t.Errorf("Footer and Key hints are not the last two lines:\n%s", s.screen())
	}
	checkGolden(t, "tview-footer.txt", goldenChrome(s, "Footer warning", 100, 14))

	none := startTview(t, tviewModel(""), 100, 14)
	if got := none.lines()[12]; !strings.HasPrefix(got, "└") {
		t.Errorf("a blank Footer line is drawn: %q\n%s", got, none.screen())
	}
}

func TestTviewHelpBoxOpensOverThePickerAndEscClosesItWithoutCancelling(t *testing.T) {
	s := startTview(t, tviewModel(""), 120, 30)
	s.typeText("?")
	screen := s.waitFor("the Help box", func(screen string) bool { return strings.Contains(screen, "Keyboard shortcuts") })
	for _, want := range []string{"esc: close", "ctrl-w", "delete the Filter term", "shift-tab", "ctrl-k", "pgdn"} {
		if !strings.Contains(screen, want) {
			t.Errorf("Help box lacks %q:\n%s", want, screen)
		}
	}
	if !strings.Contains(strings.Split(screen, "\n")[0], "❯") {
		t.Errorf("the Query line is not visible above the box:\n%s", screen)
	}
	checkGolden(t, "tview-help.txt", goldenChrome(s, "Help box", 120, 30))

	// The box takes the keys: nothing reaches the Query or the Selection.
	s.typeText("xyz")
	s.key(tcell.KeyDown, 0)
	s.key(tcell.KeyEsc, 0)
	screen = s.waitFor("the Help box to close", func(screen string) bool { return !strings.Contains(screen, "Keyboard shortcuts") })
	if strings.Contains(strings.Split(screen, "\n")[0], "x") {
		t.Errorf("keys leaked through the Help box:\n%s", screen)
	}
	s.key(tcell.KeyEsc, 0)
	if act, err := s.result(); err != nil || act.Kind != ActionCancel {
		t.Errorf("second Esc: got %+v, %v; want cancel", act, err)
	}
}

func TestTviewF1OpensTheHelpBoxWhateverTheQueryAndFitsASmallScreen(t *testing.T) {
	s := startTview(t, tviewModel("web"), 60, 12)
	s.key(tcell.KeyF1, 0)
	s.waitFor("the Help box", func(screen string) bool { return strings.Contains(screen, "Keyboard shortcuts") })
	for _, l := range s.lines() {
		if n := len([]rune(l)); n > 60 {
			t.Errorf("a line of %d cells on a 60 cell screen: %q", n, l)
		}
	}
	s.typeText("q")
	s.waitFor("q to close the box", func(screen string) bool { return !strings.Contains(screen, "Keyboard shortcuts") })
	if !strings.Contains(s.lines()[0], "❯ web") {
		t.Errorf("the Query was changed:\n%s", s.screen())
	}
}

// hintAfterQuery is the hint beside the Query: the Caret's cell, then the gap.
var hintAfterQuery = regexp.MustCompile(`^❯ zzzzzzzz:x {3}unknown key zzzzzzzz$`)

func TestTviewUnknownKeyHintIsTheSameAsBefore(t *testing.T) {
	m := tviewModel("zzzzzzzz:x")
	m.SetHint(func(q string) string { return unknownKeyHintFor(tviewHosts(), q) })
	if got := startTview(t, m, 80, 14).lines()[0]; !hintAfterQuery.MatchString(got) {
		t.Errorf("wide: %q", got)
	}
	if got := startTview(t, m, 24, 14).lines()[0]; strings.Contains(got, "unknown") || !strings.Contains(got, "zzzzzzzz:x") {
		t.Errorf("narrow: %q", got)
	}
	if got := startTview(t, tviewModel("zzzzzzzz:x"), 80, 14).lines()[0]; strings.Contains(got, "unknown") {
		t.Errorf("no hint func, but %q", got)
	}
}

func TestTviewCaretBlinksAndNeverMovesTheQuery(t *testing.T) {
	s := startTviewBlinking(t, tviewModel("web"), 100, 14, 20*time.Millisecond)
	seenOn, seenOff := false, false
	deadline := time.Now().Add(5 * time.Second)
	for !(seenOn && seenOff) {
		if time.Now().After(deadline) {
			t.Fatalf("the Caret did not blink: on=%v off=%v", seenOn, seenOff)
		}
		if got := s.lines()[0]; got != "❯ web" {
			t.Fatalf("the Query line changed while blinking: %q", got)
		}
		if attrsOf(s.cellAt(5, 0).Style)&tcell.AttrReverse != 0 { // the Caret is the cell after "❯ web"
			seenOn = true
		} else {
			seenOff = true
		}
		time.Sleep(3 * time.Millisecond)
	}
}
