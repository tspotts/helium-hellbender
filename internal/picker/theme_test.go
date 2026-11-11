package picker

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// themeRows are the Theme modal's rows, top to bottom.
const (
	rowTileFlow = iota
	rowLayout
	rowSelection
	rowHighlight
	rowAutocomplete
	rowEmptyChoices
)

// themeModel is a Picker with the Theme modal open on its first row and a
// SaveTheme that records what it was given.
func themeModel(saved *[][]settings.Change) Model {
	m := New(engine, "web")
	m.SetComplete(func(term, rest string) []search.Completion { return nil })
	m.SaveTheme = func(c []settings.Change) (string, error) {
		*saved = append(*saved, c)
		return "/cfg/config.toml", nil
	}
	return press(m, KeyTheme)
}

// onRow moves the modal's focus to row i, from the first row.
func onRow(m Model, i int) Model {
	for range i {
		m = press(m, KeyDown)
	}
	return m
}

func TestCtrlTOpensTheThemeModalOverThePicker(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	if !m.ThemeOpen() {
		t.Fatal("KeyTheme did not open the Theme modal")
	}
	got := screen(m, 100, 30)
	for _, want := range []string{"Theme", "picker_layout", "picker_highlight", "picker_selection",
		"tile_flow", "picker_empty_choices", "picker_autocomplete", "stacked", "underline", "marker", "strips", "dim", "true", "enter", "esc"} {
		if !strings.Contains(got, want) {
			t.Fatalf("modal lacks %q:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "web1.example.com") {
		t.Fatalf("the Picker is not drawn behind the modal:\n%s", got)
	}
}

func TestThemeModalTakesTheKeysAndEscDoesNotCancelThePicker(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	m = typeString(m, "xyz")
	m = press(m, KeyBackspace, KeyDeleteToStart)
	if m.Query != "web" {
		t.Fatalf("keys leaked through the modal: Query=%q", m.Query)
	}
	m, act := m.Update(Key{Kind: KeyEsc})
	if m.ThemeOpen() || act.Kind != ActionNone {
		t.Fatalf("Esc: ThemeOpen=%v act=%+v", m.ThemeOpen(), act)
	}
	if _, act = m.Update(Key{Kind: KeyEsc}); act.Kind != ActionCancel {
		t.Fatalf("a second Esc did not cancel the Picker: %+v", act)
	}
}

func TestArrowKeysPreviewASettingAtOnce(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	m = press(m, KeyRight)
	if m.Options.TileFlow != settings.TileFlowColumns {
		t.Fatalf("TileFlow = %v, want columns", m.Options.TileFlow)
	}
	m = press(m, KeyDown, KeyRight)
	if m.Options.Layout != settings.LayoutSideBySide {
		t.Fatalf("Layout = %v, want side-by-side", m.Options.Layout)
	}
	m = press(m, KeyDown, KeyRight, KeyDown, KeyRight)
	if m.Options.SelectionStyle != settings.SelectionStyleBar ||
		m.Options.Highlight != settings.HighlightBarber { // underline is last of the static styles
		t.Fatalf("Options = %+v", m.Options)
	}
	m = press(m, KeyDown, KeyDown, KeyRight)
	if m.Options.EmptyChoices != settings.EmptyChoicesHide {
		t.Fatalf("Options = %+v", m.Options)
	}
}

func TestPreviewShowsInTheFrameBehindTheModal(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	before := screen(m, 160, 40)
	after := screen(press(m, KeyRight), 160, 40) // stacked to side-by-side
	if before == after {
		t.Fatal("the frame did not change when the layout was previewed")
	}
}

func TestValuesWrapAtEitherEnd(t *testing.T) {
	var saved [][]settings.Change
	m := press(onRow(themeModel(&saved), rowLayout), KeyLeft)
	if m.Options.Layout != settings.LayoutAuto {
		t.Fatalf("Left from the first value: Layout = %v, want auto", m.Options.Layout)
	}
	m = press(m, KeyRight)
	if m.Options.Layout != settings.LayoutStacked {
		t.Fatalf("Right from the last value: Layout = %v, want stacked", m.Options.Layout)
	}
}

func TestEscRevertsEveryPreviewedSetting(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	before, autocomplete := m.Options, m.Autocomplete()
	m = press(m, KeyRight, KeyDown, KeyRight, KeyDown, KeyRight)
	m = press(m, KeyDown, KeyDown, KeyRight) // from the selection row to autocomplete: off
	m = press(m, KeyEsc)
	if m.Options != before || m.Autocomplete() != autocomplete {
		t.Fatalf("Options = %+v autocomplete=%v, want %+v %v", m.Options, m.Autocomplete(), before, autocomplete)
	}
	if len(saved) != 0 {
		t.Fatalf("Esc saved: %v", saved)
	}
}

func TestRRevertsButKeepsTheModalOpen(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	before := m.Options
	m = press(m, KeyRight, KeyDown, KeyRight)
	m, _ = m.Update(Key{Kind: KeyRune, Rune: 'r'})
	if m.Options != before || !m.ThemeOpen() {
		t.Fatalf("after r: Options=%+v ThemeOpen=%v", m.Options, m.ThemeOpen())
	}
}

func TestEnterSavesOnlyWhatChanged(t *testing.T) {
	var saved [][]settings.Change
	m := New(engine, "web")
	m.Options.TileFlow = settings.TileFlowColumns // as if a flag set it: not changed in the modal
	m.SaveTheme = func(c []settings.Change) (string, error) {
		saved = append(saved, c)
		return "/cfg/config.toml", nil
	}
	m = press(m, KeyTheme, KeyDown, KeyRight, KeyDown, KeyDown, KeyRight)
	m, act := m.Update(Key{Kind: KeyEnter})
	want := [][]settings.Change{{
		{Key: "picker_layout", Value: `"side-by-side"`},
		{Key: "picker_highlight", Value: `"barber"`},
	}}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %v, want %v", saved, want)
	}
	if m.ThemeOpen() || act.Kind != ActionNone {
		t.Fatalf("after Enter: ThemeOpen=%v act=%+v", m.ThemeOpen(), act)
	}
	if m.Options.Layout != settings.LayoutSideBySide || m.Options.Highlight != settings.HighlightBarber {
		t.Fatalf("the saved look was not kept: %+v", m.Options)
	}
	if !strings.Contains(m.Footer, "/cfg/config.toml") {
		t.Fatalf("Footer %q does not say where the theme was saved", m.Footer)
	}
}

func TestEnterWithNothingChangedSavesNothing(t *testing.T) {
	var saved [][]settings.Change
	m := press(themeModel(&saved), KeyEnter)
	if m.ThemeOpen() || len(saved) != 0 {
		t.Fatalf("ThemeOpen=%v saved=%v", m.ThemeOpen(), saved)
	}
}

func TestSavingTheAutocompleteSettingWritesABareBool(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	if !m.Autocomplete() {
		t.Fatal("SetComplete did not turn autocomplete on")
	}
	m = press(onRow(m, rowAutocomplete), KeyRight)
	if m.Autocomplete() {
		t.Fatal("the preview did not turn autocomplete off")
	}
	press(m, KeyEnter)
	want := [][]settings.Change{{{Key: "picker_autocomplete", Value: "false"}}}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %v, want %v", saved, want)
	}
}

func TestAFailedSaveKeepsTheModalAndThePreview(t *testing.T) {
	m := New(engine, "web")
	m.SaveTheme = func([]settings.Change) (string, error) { return "", errors.New("disk full") }
	m = press(m, KeyTheme, KeyDown, KeyRight, KeyEnter)
	if !m.ThemeOpen() || m.Options.Layout != settings.LayoutSideBySide {
		t.Fatalf("ThemeOpen=%v Layout=%v", m.ThemeOpen(), m.Options.Layout)
	}
	if got := screen(m, 100, 30); !strings.Contains(got, "disk full") {
		t.Fatalf("the modal does not show the error:\n%s", got)
	}
}

func TestEnterWithoutAConfigFileSaysSo(t *testing.T) {
	m := press(New(engine, "web"), KeyTheme, KeyRight, KeyEnter)
	if !m.ThemeOpen() {
		t.Fatal("the modal closed though nothing was saved")
	}
	if got := screen(m, 100, 30); !strings.Contains(got, "no config file") {
		t.Fatalf("the modal does not say why:\n%s", got)
	}
}

func TestThemeModalIsCutToASmallTerminal(t *testing.T) {
	var saved [][]settings.Change
	m := themeModel(&saved)
	if lines := strings.Split(strings.TrimRight(m.View(40, 8), "\n"), "\n"); len(lines) > 8 {
		t.Fatalf("%d lines in an 8-line terminal", len(lines))
	}
}

func TestHelpBoxListsTheThemeKeys(t *testing.T) {
	got := screen(press(New(engine, "web"), KeyHelp), 100, 40)
	for _, want := range []string{"ctrl-t, F2", "theme"} {
		if !strings.Contains(got, want) {
			t.Fatalf("help box lacks %q:\n%s", want, got)
		}
	}
}

// Previewing onto an Animated Highlight must start the Phase timer, and
// previewing off it must let the timer lapse: the timer otherwise only starts
// when the configured Highlight is animated.
func TestPreviewingAnAnimatedHighlightStartsThePhaseTimer(t *testing.T) {
	var saved [][]settings.Change
	p := &program{m: themeModel(&saved), w: 100, h: 30}
	_, cmd := p.apply([]Key{{Kind: KeyDown}, {Kind: KeyDown}, {Kind: KeyDown}, {Kind: KeyLeft}}) // sunset: static
	if cmd != nil {
		t.Fatal("a static Highlight started the Phase timer")
	}
	_, cmd = p.apply([]Key{{Kind: KeyPageDown}}) // eight further: animated
	if cmd == nil || !Animated(p.m.Options.Highlight) {
		t.Fatalf("Highlight %v: Phase timer started = %v", p.m.Options.Highlight, cmd != nil)
	}
	p.m.Phase = 0
	if _, cmd = p.update(shimmerMsg{}); cmd == nil || p.m.Phase != 1 {
		t.Fatalf("the timer did not run on: Phase=%d cmd=%v", p.m.Phase, cmd != nil)
	}
	p.m.Options.Highlight = settings.HighlightAmber // previewed away
	if _, cmd = p.update(shimmerMsg{}); cmd != nil {
		t.Fatal("the Phase timer kept running on a static Highlight")
	}
}

// The Theme modal's rows run from how the Host detail is built to how the
// Picker is driven; docs/configuration.md and the Example list them the same way.
func TestThemeRowsOrder(t *testing.T) {
	want := []string{"tile_flow", "picker_layout", "picker_selection", "picker_highlight",
		"picker_autocomplete", "picker_empty_choices"}
	var got []string
	for _, r := range themeRows {
		got = append(got, r.key)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("themeRows keys = %v, want %v", got, want)
	}
}
