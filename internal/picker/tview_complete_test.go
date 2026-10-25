package picker

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// regionsHosts has three prod Hosts (two in alpha, one in bravo) and a dev
// Host in cobalt, so under env:prod the Choice region:cobalt is Empty.
func regionsHosts() []model.Host {
	return []model.Host{
		envRegionHost("h1.example.com", "prod", "alpha"), envRegionHost("h2.example.com", "prod", "alpha"),
		envRegionHost("h3.example.com", "prod", "bravo"), envRegionHost("h4.example.com", "dev", "cobalt"),
	}
}

// tviewCompleting is a tview Picker Model over hs with completion on.
func tviewCompleting(hs []model.Host, query string, e settings.EmptyChoices) Model {
	m := completingWithin(hs, query, e)
	m.Options.Layout = settings.LayoutSideBySide
	return m
}

// attrsOfText is the attributes of the first cell of the first occurrence of text on screen.
func (s *tviewSession) attrsOfText(text string) tcell.AttrMask {
	s.t.Helper()
	cs, w, _ := s.sim.snapshot()
	for y, line := range s.lines() {
		if i := strings.Index(line, text); i >= 0 {
			return attrsOf(cs[y*w+len([]rune(line[:i]))].Style)
		}
	}
	s.t.Fatalf("screen lacks %q:\n%s", text, s.screen())
	return 0
}

func (s *tviewSession) tab() { s.key(tcell.KeyTab, 0) }

func TestTviewTabOpensTheCompletionBoxWithEachChoiceAndItsHostCount(t *testing.T) {
	s := startTview(t, tviewCompleting(regionsHosts(), "env:prod region:", settings.EmptyChoicesKeep), 100, 20)
	s.tab()
	screen := s.waitFor("the Completion box", func(screen string) bool { return strings.Contains(screen, "bravo") })
	for _, re := range []string{`▌ alpha\s+2`, `\bbravo\s+1`, `\bcobalt\s+0`, `region:alpha · 2 hosts · 1/3 · type to narrow`} {
		if !regexp.MustCompile(re).MatchString(screen) {
			t.Errorf("screen lacks %q:\n%s", re, screen)
		}
	}
	lines := s.lines()
	if !strings.HasPrefix(lines[0], "❯ env:prod region:") || !strings.Contains(lines[1], "alpha") {
		t.Errorf("the box is not directly under the Query line:\n%s", screen)
	}
	if !strings.HasSuffix(lines[19], "tab: next  enter: accept  esc: close") {
		t.Errorf("Key hints do not follow the open box: %q", lines[19])
	}
	checkGolden(t, "tview-complete-open.txt", goldenChrome(s, "open Completion box", 100, 20))
}

func TestTviewCompletionBoxIsThreeColumnsOfSixRowsPaged(t *testing.T) {
	var hs []model.Host
	for i := 1; i <= 40; i++ {
		hs = append(hs, envRegionHost(fmt.Sprintf("h%02d.example.com", i), "prod", fmt.Sprintf("r%02d", i)))
	}
	s := startTview(t, tviewCompleting(hs, "region:", settings.EmptyChoicesKeep), 100, 30)
	s.tab()
	screen := s.waitFor("the first page", func(screen string) bool { return strings.Contains(screen, "page 1/3") })
	lines := s.lines()
	// Filled down then across: r01..r06 in column one, r07..r12 in two, r13..r18 in three.
	if !regexp.MustCompile(`▌ r01\s+1\s+r07\s+1\s+r13\s+1`).MatchString(lines[1]) ||
		!regexp.MustCompile(`r06\s+1\s+r12\s+1\s+r18\s+1`).MatchString(lines[6]) {
		t.Errorf("grid is not three columns of six rows, down then across:\n%s", screen)
	}
	if strings.Contains(screen, "r19") {
		t.Errorf("the first page holds more than 18 Choices:\n%s", screen)
	}
	s.key(tcell.KeyPgDn, 0)
	screen = s.waitFor("the second page", func(screen string) bool { return strings.Contains(screen, "page 2/3") })
	if !strings.Contains(screen, "▌ r19") || strings.Contains(screen, "r01 ") {
		t.Errorf("second page wrong:\n%s", screen)
	}
	checkGolden(t, "tview-complete-paged.txt", goldenChrome(s, "paged Completion box", 100, 30))
}

func TestTviewChoicePreviewDrawsHostListHighlightHostDetailAndMatchCountForTheSelectedChoice(t *testing.T) {
	s := startTview(t, tviewCompleting(regionsHosts(), "env:prod region:", settings.EmptyChoicesKeep), 100, 20)
	s.tab()
	s.waitFor("the Completion box", func(screen string) bool { return strings.Contains(screen, "bravo") })
	if screen := s.screen(); !strings.Contains(screen, "2/2  · previewing region:alpha") || strings.Contains(screen, "h3.example.com") {
		t.Errorf("preview of alpha is wrong:\n%s", screen)
	}
	s.key(tcell.KeyDown, 0)
	screen := s.waitFor("the preview of bravo", func(screen string) bool { return strings.Contains(screen, "previewing region:bravo") })
	if !strings.Contains(screen, "1/1  · previewing region:bravo") || !strings.Contains(screen, "h3.example.com") ||
		strings.Contains(screen, "h1.example.com") {
		t.Errorf("Host list and Match count do not follow the selected Choice:\n%s", screen)
	}
	if !strings.Contains(screen, "inv · s") {
		t.Errorf("Host detail does not describe the previewed Host:\n%s", screen)
	}
	if !strings.Contains(s.styled(), "underline") {
		t.Errorf("the previewed Filter term is not Highlighted:\n%s", s.styled())
	}
	checkGolden(t, "tview-complete-preview.txt", goldenChrome(s, "Choice preview", 100, 20))
}

func TestTviewEmptyChoicesAreDimHiddenOrKept(t *testing.T) {
	for _, c := range []struct {
		mode    settings.EmptyChoices
		shown   bool
		wantDim bool
	}{
		{settings.EmptyChoicesDim, true, true},
		{settings.EmptyChoicesHide, false, false},
		{settings.EmptyChoicesKeep, true, false},
	} {
		t.Run(fmt.Sprint(c.mode), func(t *testing.T) {
			s := startTview(t, tviewCompleting(regionsHosts(), "env:prod region:", c.mode), 100, 20)
			s.tab()
			screen := s.waitFor("the Completion box", func(screen string) bool { return strings.Contains(screen, "bravo") })
			if got := strings.Contains(screen, "cobalt"); got != c.shown {
				t.Fatalf("cobalt shown = %v, want %v:\n%s", got, c.shown, screen)
			}
			if !c.shown {
				return
			}
			if dim := s.attrsOfText("cobalt")&tcell.AttrDim != 0; dim != c.wantDim {
				t.Errorf("cobalt dim = %v, want %v", dim, c.wantDim)
			}
			if s.attrsOfText("bravo")&tcell.AttrDim != 0 {
				t.Errorf("a Choice with Hosts is dim")
			}
		})
	}
}

func TestTviewCompletionBoxClosesOnEscCaretMoveAndNoMatchesAndEscDoesNotCancel(t *testing.T) {
	open := func() *tviewSession {
		s := startTview(t, tviewCompleting(regionsHosts(), "env:prod region:", settings.EmptyChoicesKeep), 100, 20)
		s.tab()
		s.waitFor("the Completion box", func(screen string) bool { return strings.Contains(screen, "bravo") })
		return s
	}
	closed := func(s *tviewSession, why string) {
		t.Helper()
		screen := s.waitFor(why, func(screen string) bool { return !strings.Contains(screen, "cobalt") })
		if strings.Contains(screen, "previewing") {
			t.Errorf("%s: the Match count still counts a preview:\n%s", why, screen)
		}
	}

	s := open()
	s.key(tcell.KeyEsc, 0)
	closed(s, "Esc to close the box")
	if !strings.Contains(s.screen(), "3/3") {
		t.Errorf("the typed Query's results are not back:\n%s", s.screen())
	}
	select {
	case r := <-s.done:
		t.Fatalf("Esc closing the box ended the Picker: %+v", r)
	default:
	}

	s = open()
	s.key(tcell.KeyHome, 0) // Left and Right move between columns while the box is open
	closed(s, "a Caret move to close the box")

	s = open()
	s.typeText("zzz")
	closed(s, "no matches to close the box")
}
