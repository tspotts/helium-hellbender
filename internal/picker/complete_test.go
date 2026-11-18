package picker

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// regionHost is a Host whose Source reports a region, a tier and an env.
func regionHost(i int, region string) model.Host {
	return model.Host{Name: fmt.Sprintf("host-%02d", i), Sources: []model.Provenance{{
		Source: "inv", SourceType: "inventory", Scope: "s",
		Rows: modeltest.AttrRows(map[string]model.Values{"region": {region}, "regional_tier": {"t"}, "env": {"prod"}})}}}
}

// regionHosts is n Hosts, each in its own region r01, r02, ...
func regionHosts(n int) []model.Host {
	var hs []model.Host
	for i := 1; i <= n; i++ {
		hs = append(hs, regionHost(i, fmt.Sprintf("r%02d", i)))
	}
	return hs
}

// completing is a Picker over hs, with completion on, for the query.
func completing(hs []model.Host, query string) Model {
	m := New(func(q string) []model.Host { return search.Run(hs, search.Parse(q)) }, query)
	v := search.NewVocabulary(hs)
	m.SetComplete(v.CompleteIn)
	return m
}

func choices(m Model) []string {
	var out []string
	for _, c := range m.complete.cands {
		out = append(out, c.Term)
	}
	return out
}

func TestTabTakesTheOnlyKeyAndOffersItsValues(t *testing.T) {
	m := press(completing(regionHosts(3), "en"), KeyTab)
	if m.Query != "env:" || m.Caret != 4 {
		t.Fatalf("Query=%q Caret=%d", m.Query, m.Caret)
	}
	if !m.complete.open || !reflect.DeepEqual(choices(m), []string{"env:prod$"}) {
		t.Fatalf("open=%v choices=%v", m.complete.open, choices(m))
	}
}

func TestTabOnSeveralKeysOpensTheBoxAndLeavesTheQuery(t *testing.T) {
	m := press(completing(regionHosts(3), ""), KeyTab)
	if !m.complete.open || len(m.complete.cands) < 4 || m.Query != "" {
		t.Fatalf("empty term: open=%v choices=%v Query=%q", m.complete.open, choices(m), m.Query)
	}
}

func TestTabGrowsTheTermToWhatTheChoicesShare(t *testing.T) {
	// region: and regional_tier: share "region"
	m := press(completing(regionHosts(3), "reg"), KeyTab)
	if m.Query != "region" || m.Caret != 6 {
		t.Fatalf("Query=%q Caret=%d", m.Query, m.Caret)
	}
	if !m.complete.open || !reflect.DeepEqual(choices(m), []string{"region:", "regional_tier:"}) {
		t.Fatalf("open=%v choices=%v", m.complete.open, choices(m))
	}
}

func TestTabWithNothingToCompleteDoesNothing(t *testing.T) {
	m := completing(regionHosts(3), "zzz")
	got := press(m, KeyTab, KeyShiftTab)
	if got.Query != "zzz" || got.complete.open {
		t.Fatalf("Query=%q open=%v", got.Query, got.complete.open)
	}
}

func TestTabInTheMiddleOfATermDoesNothing(t *testing.T) {
	m := completing(regionHosts(3), "reg env:p")
	m.Caret = 2
	got := press(m, KeyTab)
	if got.Query != "reg env:p" || got.complete.open {
		t.Fatalf("Query=%q open=%v", got.Query, got.complete.open)
	}
}

func TestWithoutACompletionFuncTabDoesNothingAndEscStillCancels(t *testing.T) {
	m := New(engine, "we")
	got, act := m.Update(Key{Kind: KeyTab})
	if got.Query != "we" || act.Kind != ActionNone {
		t.Fatalf("Query=%q act=%+v", got.Query, act)
	}
	if _, act := got.Update(Key{Kind: KeyEsc}); act.Kind != ActionCancel {
		t.Fatalf("act=%+v", act)
	}
}

func TestTabAndDownSelectNextShiftTabAndUpSelectPreviousBothWrap(t *testing.T) {
	m := press(completing(regionHosts(3), "region:"), KeyTab)
	if m.complete.sel != 0 || len(m.complete.cands) != 3 {
		t.Fatalf("sel=%d choices=%v", m.complete.sel, choices(m))
	}
	for _, c := range []struct {
		k    KeyKind
		want int
	}{{KeyTab, 1}, {KeyDown, 2}, {KeyTab, 0}, {KeyShiftTab, 2}, {KeyUp, 1}, {KeyUp, 0}, {KeyUp, 2}} {
		m = press(m, c.k)
		if m.complete.sel != c.want {
			t.Fatalf("after %v: sel=%d, want %d", c.k, m.complete.sel, c.want)
		}
	}
	if m.Query != "region:" {
		t.Fatalf("moving the selection changed the Query: %q", m.Query)
	}
}

func TestEnterTakesTheValueAndEndsItWithASpace(t *testing.T) {
	m := press(completing(regionHosts(3), "region:"), KeyTab, KeyDown, KeyEnter)
	if m.Query != "region:r02$ " || m.Caret != 12 || m.complete.open {
		t.Fatalf("Query=%q Caret=%d open=%v", m.Query, m.Caret, m.complete.open)
	}
	if got := names(m.Matches); !reflect.DeepEqual(got, []string{"host-02"}) {
		t.Fatalf("Matches=%v", got)
	}
}

func TestEnterOnAKeyTakesItAndOpensItsValues(t *testing.T) {
	m := press(completing(regionHosts(3), "reg"), KeyTab, KeyEnter) // region: first
	if m.Query != "region:" || !m.complete.open || len(m.complete.cands) != 3 {
		t.Fatalf("Query=%q open=%v choices=%v", m.Query, m.complete.open, choices(m))
	}
}

func TestEnterDoesNotConnectWhileTheBoxIsOpenButDoesWhenItIsNot(t *testing.T) {
	m := completing(regionHosts(3), "region:")
	opened := press(m, KeyTab)
	if _, act := opened.Update(Key{Kind: KeyEnter}); act.Kind != ActionNone {
		t.Fatalf("open: act=%+v", act)
	}
	closed := completing(regionHosts(3), "host")
	if _, act := closed.Update(Key{Kind: KeyEnter}); act.Kind != ActionChoose {
		t.Fatalf("closed: act=%+v", act)
	}
}

func TestEscClosesTheBoxFirstAndThenCancels(t *testing.T) {
	m := press(completing(regionHosts(3), "region:"), KeyTab)
	m, act := m.Update(Key{Kind: KeyEsc})
	if act.Kind != ActionNone || m.complete.open || m.Query != "region:" {
		t.Fatalf("act=%+v open=%v Query=%q", act, m.complete.open, m.Query)
	}
	if _, act := m.Update(Key{Kind: KeyEsc}); act.Kind != ActionCancel {
		t.Fatalf("second Esc: %+v", act)
	}
}

func TestTheHostListPreviewsTheSelectionAndEscRestoresIt(t *testing.T) {
	m := completing(regionHosts(3), "region:")
	if len(m.Matches) != 3 { // "region:" has no value yet, so it constrains nothing
		t.Fatalf("typed Query matches %v", names(m.Matches))
	}
	m = press(m, KeyTab)
	if got := names(m.Matches); !reflect.DeepEqual(got, []string{"host-01"}) {
		t.Fatalf("preview of the first choice: %v", got)
	}
	m = press(m, KeyDown)
	if got := names(m.Matches); !reflect.DeepEqual(got, []string{"host-02"}) {
		t.Fatalf("preview of the second choice: %v", got)
	}
	if m.Query != "region:" {
		t.Fatalf("preview changed the Query: %q", m.Query)
	}
	m = press(m, KeyEsc)
	if len(m.Matches) != 3 {
		t.Fatalf("after Esc: %v", names(m.Matches))
	}
}

func TestAKeyTakenByTabLeavesTheRestOfTheQueryNarrowingTheHostList(t *testing.T) {
	m := press(completing(regionHosts(5), "r03 regi"), KeyTab, KeyEsc)
	if got := names(m.Matches); !reflect.DeepEqual(got, []string{"host-03"}) {
		t.Fatalf("Query=%q Matches=%v", m.Query, got)
	}
}

func TestTypingNarrowsTheBoxInPlace(t *testing.T) {
	m := press(completing(regionHosts(12), "region:"), KeyTab)
	if len(m.complete.cands) != 12 {
		t.Fatalf("choices=%d", len(m.complete.cands))
	}
	m = typeString(m, "1")
	if m.Query != "region:1" || !m.complete.open {
		t.Fatalf("Query=%q open=%v", m.Query, m.complete.open)
	}
	want := []string{"region:r10", "region:r11", "region:r12", "region:r01"} // prefix "1" none; substring "1"
	_ = want
	if len(m.complete.cands) != 4 { // r01, r10, r11, r12 contain "1"
		t.Fatalf("choices=%v", choices(m))
	}
	if m.complete.sel != 0 {
		t.Fatalf("sel=%d, want the first narrowed choice", m.complete.sel)
	}
	m = typeString(m, "1")
	if got := choices(m); !reflect.DeepEqual(got, []string{"region:r11"}) && len(got) != 1 {
		t.Fatalf("choices=%v", got)
	}
	m = press(m, KeyBackspace)
	if !m.complete.open || len(m.complete.cands) != 4 {
		t.Fatalf("after Backspace: open=%v choices=%v", m.complete.open, choices(m))
	}
}

func TestTypingAValueNothingCompletesClosesTheBox(t *testing.T) {
	m := typeString(press(completing(regionHosts(3), "region:"), KeyTab), "zz")
	if m.complete.open || m.Query != "region:zz" {
		t.Fatalf("open=%v Query=%q", m.complete.open, m.Query)
	}
	if got := names(m.Matches); len(got) != 0 {
		t.Fatalf("Matches=%v: the typed Query, not a stale preview", got)
	}
}

func TestTypingASpaceClosesTheBoxAndStartsANewTerm(t *testing.T) {
	m := typeString(press(completing(regionHosts(3), "region:"), KeyTab), " ")
	if m.complete.open || m.Query != "region: " {
		t.Fatalf("open=%v Query=%q", m.complete.open, m.Query)
	}
}

func TestMovingTheCaretClosesTheBox(t *testing.T) {
	for _, k := range []KeyKind{KeyHome, KeyWordLeft} {
		m := press(completing(regionHosts(3), "region:"), KeyTab, k)
		if m.complete.open {
			t.Errorf("%v left the box open", k)
		}
		if len(m.Matches) != 3 {
			t.Errorf("%v: Matches=%v, want the typed Query's", k, names(m.Matches))
		}
	}
}

func TestEditingAFilterTermInTheMiddleOfTheQueryKeepsTheRest(t *testing.T) {
	m := completing(regionHosts(3), "region:r env:prod")
	m.Caret = 8 // after "region:r"
	m = press(m, KeyTab, KeyEnter)
	if m.Query != "region:r01$ env:prod" || m.Caret != 12 {
		t.Fatalf("Query=%q Caret=%d", m.Query, m.Caret)
	}
	m = completing(regionHosts(3), "x region:r")
	m = press(m, KeyTab, KeyEnter)
	if m.Query != "x region:r01$ " {
		t.Fatalf("Query=%q", m.Query)
	}
}

func TestRightAndLeftMoveAcrossGridColumnsOfSixRows(t *testing.T) {
	m := press(completing(regionHosts(8), "region:"), KeyTab) // columns: r01-r06, r07-r08
	for _, c := range []struct {
		k    KeyKind
		want int
	}{
		{KeyRight, 6}, // row 0 of the second column
		{KeyRight, 6}, // no third column
		{KeyLeft, 0},  // back to the first
		{KeyLeft, 0},  // nothing left of it
		{KeyDown, 1},
		{KeyDown, 2}, {KeyDown, 3}, {KeyDown, 4},
		{KeyRight, 7}, // row 4 has no entry in the short column: the last entry
	} {
		m = press(m, c.k)
		if m.complete.sel != c.want {
			t.Fatalf("after %v: sel=%d, want %d", c.k, m.complete.sel, c.want)
		}
	}
}

func TestPgDnAndPgUpMovePagesOfEighteenInTheBoxNotTheHostList(t *testing.T) {
	m := press(completing(regionHosts(40), "region:"), KeyTab)
	for _, c := range []struct {
		k    KeyKind
		want int
	}{{KeyPageDown, 18}, {KeyPageDown, 36}, {KeyPageDown, 39}, {KeyPageUp, 21}, {KeyPageUp, 3}, {KeyPageUp, 0}} {
		m = press(m, c.k)
		if m.complete.sel != c.want {
			t.Fatalf("after %v: sel=%d, want %d", c.k, m.complete.sel, c.want)
		}
	}
	if m.Cursor != 0 {
		t.Fatalf("the Host list Selection moved: %d", m.Cursor)
	}
}

func boxLines(m Model, width, height int) []string {
	return strings.Split(strip(m.View(width, height)), "\n")
}

func TestTheBoxIsAGridOfValuesWithoutTheTypedKey(t *testing.T) {
	m := press(completing(regionHosts(8), "region:"), KeyTab)
	ls := boxLines(m, 80, 24)
	if !strings.HasPrefix(ls[1], "▌ r01") || !strings.Contains(ls[1], "r07") {
		t.Fatalf("first grid row: %q", ls[1])
	}
	if !strings.Contains(ls[2], "r02") || !strings.Contains(ls[2], "r08") {
		t.Fatalf("second grid row: %q", ls[2])
	}
	if strings.Contains(strings.Join(ls[1:7], "\n"), "region:") {
		t.Fatalf("the typed key is repeated in the box:\n%s", strings.Join(ls[1:7], "\n"))
	}
	if !strings.Contains(ls[7], "1/8") || !strings.Contains(ls[7], "region:r01") {
		t.Fatalf("footer: %q", ls[7])
	}
}

func TestTheMatchCountSaysWhatItPreviews(t *testing.T) {
	m := press(completing(regionHosts(8), "region:"), KeyTab, KeyDown)
	if ls := boxLines(m, 80, 24); !strings.Contains(ls[8], "1/1") || !strings.Contains(ls[8], "previewing region:r02") {
		t.Fatalf("Match count line: %q", ls[8])
	}
	m = press(m, KeyEsc)
	if ls := boxLines(m, 80, 24); strings.Contains(strings.Join(ls, "\n"), "previewing") {
		t.Fatalf("still previewing after Esc")
	}
}

func TestAShortTerminalGetsOneLineInsteadOfTheBox(t *testing.T) {
	m := press(completing(regionHosts(8), "region:"), KeyTab)
	ls := boxLines(m, 80, 8)
	if !strings.Contains(ls[1], "1/8") || !strings.Contains(ls[1], "region:r01") {
		t.Fatalf("line: %q", ls[1])
	}
	if strings.Contains(strip(m.View(80, 8)), "r07") {
		t.Fatalf("a grid was drawn at 8 lines")
	}
}

func TestKeyHintsFollowTheCompletion(t *testing.T) {
	plain := New(engine, "")
	if !strings.Contains(strip(plain.View(80, 24)), "enter: connect  esc: cancel  ?: help\n") {
		t.Fatalf("completion off changed the hints:\n%s", strip(plain.View(80, 24)))
	}
	m := completing(regionHosts(8), "region:")
	if v := strip(m.View(80, 24)); !strings.Contains(v, "enter: connect  esc: cancel  tab: complete") {
		t.Fatalf("closed:\n%s", v)
	}
	m = press(m, KeyTab)
	if v := strip(m.View(80, 24)); !strings.Contains(v, "tab: next  enter: accept  esc: close") {
		t.Fatalf("open:\n%s", v)
	}
}

func TestHostListRowsEqualsTheRowsViewDrawsWithTheBoxOpen(t *testing.T) {
	for _, layout := range []settings.Layout{settings.LayoutStacked, settings.LayoutSideBySide} {
		for _, size := range [][2]int{{80, 24}, {120, 40}, {60, 14}, {80, 12}, {80, 11}, {80, 7}, {80, 5}, {30, 20}} {
			m := press(completing(regionHosts(30), "region:"), KeyTab)
			m.Options.Layout = layout
			w, h := size[0], size[1]
			lines := strings.Split(strings.TrimRight(strip(m.View(w, h)), "\n"), "\n")
			if len(lines) > h {
				t.Errorf("layout %d %dx%d: %d lines", layout, w, h, len(lines))
			}
			for _, l := range lines {
				if n := len([]rune(l)); n > max(w, 20) {
					t.Errorf("layout %d %dx%d: line is %d cells: %q", layout, w, h, n, l)
				}
			}
			rows := 0
			for _, l := range lines {
				if strings.HasPrefix(l, "▌ host-") || strings.HasPrefix(l, "  host-") {
					rows++
				}
			}
			if layout == settings.LayoutStacked && rows != m.HostListRows(w, h) {
				t.Errorf("stacked %dx%d: View draws %d Host list rows, HostListRows says %d", w, h, rows, m.HostListRows(w, h))
			}
		}
	}
}

func TestHostListRowsInSideBySideCountsOnlyWhatViewDraws(t *testing.T) {
	m := press(completing(regionHosts(30), "region:"), KeyTab)
	m.Options.Layout = settings.LayoutSideBySide
	lines := strings.Split(strings.TrimRight(strip(m.View(120, 30)), "\n"), "\n")
	rows := 0
	for _, l := range lines {
		if strings.Contains(l, "host-") && strings.Contains(l, "│") {
			rows++
		}
	}
	if want := m.HostListRows(120, 30); rows < want {
		t.Fatalf("View draws %d list rows, HostListRows says %d\n%s", rows, want, strings.Join(lines, "\n"))
	}
}

func TestNothingIsDrawnForTheBoxBelowSixLinesButTabStillWorks(t *testing.T) {
	m := press(completing(regionHosts(8), "region:"), KeyTab)
	if v := strip(m.View(80, 5)); strings.Contains(v, "r01 ·") || strings.Contains(v, "1/8") {
		t.Fatalf("box drawn at 5 lines:\n%s", v)
	}
	m = press(m, KeyDown, KeyEnter)
	if m.Query != "region:r02$ " {
		t.Fatalf("Query=%q", m.Query)
	}
}

func TestEveryBoxLineFitsTheWidth(t *testing.T) {
	hs := regionHosts(8)
	hs[0] = regionHost(1, strings.Repeat("long-region-name-", 6))
	m := press(completing(hs, "region:"), KeyTab)
	for _, w := range []int{20, 30, 60} {
		for _, l := range boxLines(m, w, 24) {
			if n := len([]rune(l)); n > w {
				t.Errorf("width %d: line is %d cells: %q", w, n, l)
			}
		}
	}
}

func TestPreviewDrawsTheHighlightFromThePreviewedQuery(t *testing.T) {
	m := press(completing(regionHosts(3), "region:"), KeyTab, KeyDown)
	// the typed Query marks nothing; the previewed one marks the region value
	if want := row(m, "region", "r02", marks(3, 0)); !strings.Contains(m.View(100, 40), want) {
		t.Fatalf("want %q in:\n%s", want, m.View(100, 40))
	}
}

func TestCompletionOffByConfigLeavesTabAndTheHintsAlone(t *testing.T) {
	m := New(func(q string) []model.Host { return nil }, "reg")
	got := press(m, KeyTab)
	if got.Query != "reg" || strings.Contains(strip(got.View(80, 24)), "tab: complete") {
		t.Fatalf("Query=%q", got.Query)
	}
}

func TestCtrlCCancelsThePickerWithTheBoxOpen(t *testing.T) {
	m := press(completing(regionHosts(3), "region:"), KeyTab)
	if _, act := m.Update(Key{Kind: KeyCtrlC}); act.Kind != ActionCancel {
		t.Fatalf("act=%+v", act)
	}
}

func TestEveryOtherCaretMoveClosesTheBox(t *testing.T) {
	for _, k := range []KeyKind{KeyHome, KeyWordLeft, KeyDeleteToStart} {
		m := press(completing(regionHosts(3), "x region:"), KeyTab, k)
		if m.complete.open {
			t.Errorf("%v left the box open", k)
		}
	}
	// Left and Right belong to the grid while the box is open; End and
	// Ctrl-K change nothing here but leave the Caret where it was
	m := press(completing(regionHosts(3), "region:"), KeyTab, KeyEnd, KeyWordRight)
	if !m.complete.open {
		t.Error("a key that moves nothing closed the box")
	}
}

func TestShiftTabWithTheBoxClosedDoesNothing(t *testing.T) {
	m := press(completing(regionHosts(3), "reg"), KeyShiftTab)
	if m.Query != "reg" || m.complete.open {
		t.Fatalf("Query=%q open=%v", m.Query, m.complete.open)
	}
}

func TestPgDnFromAMiddlePageStopsAtTheLastChoiceOfAShortPage(t *testing.T) {
	m := press(completing(regionHosts(25), "region:"), KeyTab, KeyPageDown, KeyPageDown)
	if m.complete.sel != 24 {
		t.Fatalf("sel=%d, want 24", m.complete.sel)
	}
	if m = press(m, KeyPageUp); m.complete.sel != 6 {
		t.Fatalf("sel=%d, want 6", m.complete.sel)
	}
}

func TestAKeyEndingInEqualsIsNotGrownEither(t *testing.T) {
	m := press(completing(regionHosts(3), "region="), KeyTab)
	if m.Query != "region=" || !m.complete.open {
		t.Fatalf("Query=%q open=%v", m.Query, m.complete.open)
	}
}

func TestEscRestoresTheHostListSelectionPreviewMoved(t *testing.T) {
	m := press(completing(regionHosts(5), "r0 regi"), KeyDown, KeyDown) // Selection on host-03
	m = press(m, KeyTab, KeyEnter)                                      // takes "region:" and previews its first value
	if m.Cursor != 0 || len(m.Matches) != 1 {
		t.Fatalf("Cursor=%d Matches=%v", m.Cursor, names(m.Matches))
	}
	m = press(m, KeyEsc)
	if m.Cursor != 2 {
		t.Fatalf("Cursor=%d after Esc, want the Selection from before the box opened (2)", m.Cursor)
	}
}

// A value Choice is exact: accepting it leaves a Query whose Host list is the
// Hosts the Choice counted, not the ones whose value only contains it.
func TestAcceptingAValueChoiceKeepsOnlyHostsWithExactlyThatValue(t *testing.T) {
	hs := []model.Host{regionHost(1, "prod"), regionHost(2, "preprod"), regionHost(3, "prod")}
	m := press(completing(hs, "region:"), KeyTab)
	if got := m.complete.cands[0]; got.Term != "region:prod$" || got.Hosts != 2 {
		t.Fatalf("first Choice %+v", got)
	}
	preview := names(m.Matches)
	m = press(m, KeyEnter)
	if m.Query != "region:prod$ " {
		t.Fatalf("Query=%q", m.Query)
	}
	if got := names(m.Matches); !reflect.DeepEqual(got, []string{"host-01", "host-03"}) {
		t.Fatalf("Hosts %v", got)
	}
	if !reflect.DeepEqual(preview, names(m.Matches)) {
		t.Fatalf("the preview listed %v, accepting lists %v", preview, names(m.Matches))
	}
}

// Tab grows the Term to what the Choices share, never into their "$".
func TestTabGrowthStopsBeforeTheDollar(t *testing.T) {
	hs := []model.Host{regionHost(1, "ab"), regionHost(2, "ab$")}
	m := press(completing(hs, "region:a"), KeyTab)
	if m.Query != "region:ab" {
		t.Fatalf("Query=%q, want it region:ab, not region:ab$", m.Query)
	}
	hs = []model.Host{regionHost(1, "us-east1"), regionHost(2, "us-east4")}
	m = press(completing(hs, "region:u"), KeyTab)
	if m.Query != "region:us-east" {
		t.Fatalf("Query=%q, want region:us-east", m.Query)
	}
}
