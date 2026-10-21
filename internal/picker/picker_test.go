package picker

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// TestMain forces colour so style assertions see real escape sequences even
// though the tests run without a TTY.
func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	os.Exit(m.Run())
}

var hosts = []model.Host{
	{Name: "web1.example.com", Environment: "prod", Addresses: []model.Address{
		{Kind: model.KindInternal, Value: "10.0.0.5"}, {Kind: model.KindExternal, Value: "192.0.2.5"}}},
	{Name: "web2.example.com", Environment: "dev", Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.6"}}},
	{Name: "db1.example.com", Environment: "prod"},
}

func engine(q string) []model.Host { return search.Run(hosts, search.Parse(q)) }

func names(hs []model.Host) []string {
	var out []string
	for _, h := range hs {
		out = append(out, h.Name)
	}
	return out
}

func typeString(m Model, s string) Model {
	for _, r := range s {
		m, _ = m.Update(Key{Kind: KeyRune, Rune: r})
	}
	return m
}

func TestTypingFiltersWithSameEngineAsSearch(t *testing.T) {
	m := New(engine, "")
	if len(m.Matches) != 3 {
		t.Fatalf("bare picker should list all Hosts: %v", names(m.Matches))
	}
	m = typeString(m, "web env:prod")
	if want := names(engine("web env:prod")); !reflect.DeepEqual(names(m.Matches), want) {
		t.Errorf("picker %v, search %v", names(m.Matches), want)
	}
	m, _ = m.Update(Key{Kind: KeyBackspace})
	if m.Query != "web env:pro" {
		t.Errorf("query %q", m.Query)
	}
}

func TestInitialQueryMatchesSearch(t *testing.T) {
	m := New(engine, "web")
	if !reflect.DeepEqual(names(m.Matches), names(engine("web"))) {
		t.Errorf("got %v", names(m.Matches))
	}
}

func TestCursorMovesAndClamps(t *testing.T) {
	m := New(engine, "")
	m, _ = m.Update(Key{Kind: KeyUp})
	if m.Cursor != 0 {
		t.Errorf("cursor %d", m.Cursor)
	}
	for i := 0; i < 10; i++ {
		m, _ = m.Update(Key{Kind: KeyDown})
	}
	if m.Cursor != 2 {
		t.Errorf("cursor %d", m.Cursor)
	}
	m = typeString(m, "web1") // narrowing keeps cursor in range
	if m.Cursor != 0 {
		t.Errorf("cursor %d", m.Cursor)
	}
}

func TestEnterChoosesSelectedHost(t *testing.T) {
	m := New(engine, "web1")
	_, act := m.Update(Key{Kind: KeyEnter})
	if act.Kind != ActionChoose || act.Host.Name != "web1.example.com" {
		t.Errorf("got %+v", act)
	}
}

func TestEnterWithNoMatchesDoesNothing(t *testing.T) {
	m := New(engine, "zzzzqq")
	_, act := m.Update(Key{Kind: KeyEnter})
	if act.Kind != ActionNone {
		t.Errorf("got %+v", act)
	}
}

func strip(s string) string { return ansi.Strip(s) }

func fixedHosts(hs ...model.Host) SearchFunc {
	return func(string) []model.Host { return hs }
}

// tiledHost is a Host two Sources disagree about: chef wins environment.
func tiledHost() model.Host {
	chef := model.Provenance{Source: "chef", SourceType: "chef", Scope: "chef.example.com",
		Attributes: map[string]string{"chef.policy_group": "stable", "chef.last_run": "4m ago"}}
	gcp := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj", Stale: true,
		Addresses:  []model.Address{{Kind: model.KindInternal, Value: "10.0.0.9"}},
		Labels:     []string{"team=storage", "cluster=db"},
		Attributes: map[string]string{"gcp.zone": "us-central1-a"}}
	return model.Host{Name: "x.example.com", Environment: "prod",
		Attributes: map[string]string{"chef.policy_group": "stable", "gcp.zone": "us-central1-a"},
		Sources:    []model.Provenance{chef, gcp},
		Observed: map[string][]model.Observed{
			"environment": {{Value: "prod", Provenance: chef}, {Value: "production", Provenance: gcp}},
			"os":          {{Value: "debian-12", Provenance: gcp}},
		}}
}

func TestSourceTilesAttributeEachValueToItsSource(t *testing.T) {
	tiles := sourceTiles(tiledHost())
	if len(tiles) != 2 || tiles[0].Source != "chef" || tiles[1].Source != "gcp" {
		t.Fatalf("tiles %+v", tiles)
	}
	if !tiles[1].Stale || tiles[0].Stale {
		t.Errorf("stale flags %v %v", tiles[0].Stale, tiles[1].Stale)
	}
	want0 := []tileRow{
		{Field: "environment", Value: "prod", Won: true},
		{Field: "chef.last_run", Value: "4m ago", Won: false}, // chef.last_run is not on the merged Host
		{Field: "chef.policy_group", Value: "stable", Won: true},
	}
	if !reflect.DeepEqual(tiles[0].Rows, want0) {
		t.Errorf("chef rows %+v", tiles[0].Rows)
	}
	want1 := []tileRow{
		{Field: "environment", Value: "production", Won: false}, // overridden by chef
		{Field: "os", Value: "debian-12", Won: true},
		{Field: "internal", Value: "10.0.0.9", Won: true},                            // addresses and labels of every Source are on the Host
		{Field: "labels", Values: []string{"team=storage", "cluster=db"}, Won: true}, // one grouped row, one value per label
		{Field: "gcp.zone", Value: "us-central1-a", Won: true},
	}
	if !reflect.DeepEqual(tiles[1].Rows, want1) {
		t.Errorf("gcp rows %+v", tiles[1].Rows)
	}
}

func TestViewShowsListAndFooter(t *testing.T) {
	m := New(engine, "web1")
	m.Footer = "1 scope is stale"
	v := strip(m.View(100, 24))
	for _, s := range []string{"web1.example.com", "web1", "1 scope is stale"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q:\n%s", s, v)
		}
	}
	if strings.Contains(v, "web2") {
		t.Errorf("filtered host shown:\n%s", v)
	}
}

func TestViewKeepsAddressesAndLabelsInsideTheirTile(t *testing.T) {
	v := strip(New(fixedHosts(tiledHost()), "").View(120, 30))
	above, tiles, _ := strings.Cut(v, "╭")
	for _, s := range []string{"10.0.0.9", "team=storage"} {
		if strings.Contains(above, s) {
			t.Errorf("%q leaks above the tiles:\n%s", s, v)
		}
		if !strings.Contains(tiles, s) {
			t.Errorf("tiles miss %q:\n%s", s, v)
		}
	}
}

func TestViewDrawsOneTilePerSource(t *testing.T) {
	v := strip(New(fixedHosts(tiledHost()), "").View(120, 30))
	for _, s := range []string{"chef", "chef.example.com", "gcp", "proj", "STALE",
		"stable", "4m ago", "us-central1-a", "debian-12", "production"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q:\n%s", s, v)
		}
	}
	if strings.Count(v, "STALE") != 1 {
		t.Errorf("only the stale Source's tile is badged:\n%s", v)
	}
	if strings.Count(v, "╭") != 3 { // two Source tiles plus gcp's labels sub-tile
		t.Errorf("want two tiles and a sub-tile:\n%s", v)
	}
}

func TestViewMarksValuesTheHostShows(t *testing.T) {
	v := strip(New(fixedHosts(tiledHost()), "").View(120, 30))
	// the legend, then chef: env, policy_group; gcp: os, address, labels, zone
	if strings.Count(v, "★") != 7 {
		t.Errorf("want 7 stars:\n%s", v)
	}
}

func TestViewSummarisesTilesThatDoNotFit(t *testing.T) {
	h := model.Host{Name: "x.example.com"}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		h.Sources = append(h.Sources, model.Provenance{Source: n, Scope: "s" + n})
	}
	v := strip(New(fixedHosts(h), "").View(80, 30))
	if !strings.Contains(v, "more") {
		t.Errorf("no overflow note:\n%s", v)
	}
	for _, line := range strings.Split(v, "\n") {
		if w := ansi.StringWidth(line); w > 80 {
			t.Errorf("line is %d wide: %q", w, line)
		}
	}
}

func TestViewListRowsShowOnlyTheFQDN(t *testing.T) {
	m := New(engine, "")
	m.Cursor = 2 // keep the header off the first rows
	rows := strings.Split(strip(m.View(100, 24)), "\n")[2:5]
	for _, r := range rows {
		for _, s := range []string{"10.0.0", "prod", "dev"} {
			if strings.Contains(r, s) {
				t.Errorf("row %q shows %q", r, s)
			}
		}
	}
}

func TestViewHighlightsMatchesInListAndHeader(t *testing.T) {
	h := model.Host{Name: "web1.example.com", Aliases: []string{"web1"}}
	v := New(fixedHosts(h), "wb1").View(100, 24)
	// subsequence match on the name, in the list row and again in the header
	want := hlStyle.Render("w") + "e" + hlStyle.Render("b1") + ".example.com"
	if strings.Count(v, want) < 2 {
		t.Errorf("name not highlighted in list and header:\n%q", v)
	}
	if strings.Contains(New(fixedHosts(h), "").View(100, 24), hlStyle.Render("w")) {
		t.Error("empty query must not highlight")
	}
}

func TestHighlightClipsBeforeStyling(t *testing.T) {
	got := highlight("abcdef", []bool{true, true, true, true, true, true}, 4)
	if got != hlStyle.Render("abc")+"~" {
		t.Errorf("got %q", got)
	}
}

func TestKeyFromMsg(t *testing.T) {
	for _, c := range []struct {
		msg  tea.KeyMsg
		want Key
		ok   bool
	}{
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}, Key{Kind: KeyRune, Rune: 'a'}, true},
		{tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, Key{Kind: KeyRune, Rune: ' '}, true},
		{tea.KeyMsg{Type: tea.KeyBackspace}, Key{Kind: KeyBackspace}, true},
		{tea.KeyMsg{Type: tea.KeyEnter}, Key{Kind: KeyEnter}, true},
		{tea.KeyMsg{Type: tea.KeyUp}, Key{Kind: KeyUp}, true},
		{tea.KeyMsg{Type: tea.KeyDown}, Key{Kind: KeyDown}, true},
		{tea.KeyMsg{Type: tea.KeyCtrlP}, Key{Kind: KeyUp}, true},
		{tea.KeyMsg{Type: tea.KeyCtrlN}, Key{Kind: KeyDown}, true},
		{tea.KeyMsg{Type: tea.KeyEsc}, Key{Kind: KeyEsc}, true},
		{tea.KeyMsg{Type: tea.KeyCtrlC}, Key{Kind: KeyCtrlC}, true},
		{tea.KeyMsg{Type: tea.KeyTab}, Key{}, false},
	} {
		got, ok := keyFromMsg(c.msg)
		if ok != c.ok || got != c.want {
			t.Errorf("%v: got %+v %v", c.msg, got, ok)
		}
	}
}

func TestEscAndCtrlCCancel(t *testing.T) {
	for _, k := range []Key{{Kind: KeyEsc}, {Kind: KeyCtrlC}} {
		_, act := New(engine, "").Update(k)
		if act.Kind != ActionCancel {
			t.Errorf("%v: %+v", k, act)
		}
	}
}

func TestViewGroupsLabelsUnderOneHeading(t *testing.T) {
	g := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj",
		Labels: []string{"cluster=countercache", "cost_center=syseng", "team=storage"}}
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{g, {Source: "chef", SourceType: "chef", Scope: "c"}}}
	v := strip(New(fixedHosts(h), "").View(60, 40))
	if strings.Count(v, "labels") != 1 || strings.Contains(v, "label ") {
		t.Errorf("want one 'labels' heading:\n%s", v)
	}
	for _, l := range g.Labels {
		if !strings.Contains(v, l) { // wrapped between labels, never inside one
			t.Errorf("label %q cut or missing:\n%s", l, v)
		}
	}
	if strings.Contains(v, "~") {
		t.Errorf("a label was clipped:\n%s", v)
	}
}

func TestViewHighlightsMatchesInTiles(t *testing.T) {
	v := New(fixedHosts(tiledHost()), "stable").View(120, 30)
	if !strings.Contains(v, hlStyle.Render("stable")) {
		t.Errorf("tile value not highlighted:\n%q", v)
	}
	v = New(fixedHosts(tiledHost()), "storage").View(120, 30)
	if !strings.Contains(v, "team="+hlStyle.Render("storage")) {
		t.Errorf("label not highlighted:\n%q", v)
	}
}

func TestViewDrawsABlockCaretOnlyWhileItBlinksOn(t *testing.T) {
	caret := lipgloss.NewStyle().Reverse(true).Render(" ")
	m := New(engine, "web")
	if strings.Contains(m.View(100, 24), caret) {
		t.Error("caret drawn while off")
	}
	m.CaretOn = true
	if !strings.Contains(strings.Split(m.View(100, 24), "\n")[0], caret) {
		t.Error("caret missing from the prompt line while on")
	}
}

func TestCaretBlinksOnTickAndShowsAfterAKeyPress(t *testing.T) {
	p := &program{m: New(engine, ""), w: 80, h: 24}
	p.m.CaretOn = true
	p.Update(blinkMsg{})
	if p.m.CaretOn {
		t.Error("tick should turn the caret off")
	}
	p.Update(blinkMsg{})
	if !p.m.CaretOn {
		t.Error("tick should turn the caret back on")
	}
	p.m.CaretOn = false
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("w")})
	if !p.m.CaretOn {
		t.Error("typing should show the caret")
	}
}

func TestViewDrawsLabelsInTheirOwnSubTile(t *testing.T) {
	v := strip(New(fixedHosts(tiledHost()), "").View(120, 30))
	if got := strings.Count(v, "╭"); got != 3 { // chef, gcp, and gcp's labels
		t.Errorf("want 3 boxes, got %d:\n%s", got, v)
	}
	var in bool
	for _, line := range strings.Split(v, "\n") {
		if strings.Contains(line, "team=storage") {
			in = strings.Count(line, "│") >= 4 // outer tile edge plus the sub-tile's own edges
		}
	}
	if !in {
		t.Errorf("labels are not inside a nested box:\n%s", v)
	}
}

func TestViewListsEachLabelOnItsOwnLine(t *testing.T) {
	g := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj",
		Labels: []string{"a=1", "b=2", "c=3"}}
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{g}}
	v := strip(New(fixedHosts(h), "").View(100, 40))
	for _, l := range g.Labels {
		n := 0
		for _, line := range strings.Split(v, "\n") {
			if strings.Contains(line, l) {
				n++
				for _, other := range g.Labels {
					if other != l && strings.Contains(line, other) {
						t.Errorf("labels %q and %q share a line:\n%s", l, other, v)
					}
				}
			}
		}
		if n != 1 {
			t.Errorf("label %q on %d lines:\n%s", l, n, v)
		}
	}
	if strings.Contains(v, "a=1,") {
		t.Errorf("labels are still comma-joined:\n%s", v)
	}
}

func TestViewShowsNoLabelsSectionWithoutLabels(t *testing.T) {
	g := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj"}
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{g}}
	v := strip(New(fixedHosts(h), "").View(100, 40))
	if strings.Contains(v, "labels") || strings.Count(v, "╭") != 1 {
		t.Errorf("empty labels section drawn:\n%s", v)
	}
}

func TestViewClipsALongLabelInsteadOfBreakingTheTile(t *testing.T) {
	g := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj",
		Labels: []string{"k=" + strings.Repeat("v", 80)}}
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{g}}
	v := strip(New(fixedHosts(h), "").View(50, 30))
	for _, line := range strings.Split(v, "\n") {
		if strings.Contains(line, "│") && utf8.RuneCountInString(line) > 50 { // tile lines; the legend is not ours
			t.Errorf("line wider than the terminal: %q", line)
		}
	}
	if !strings.Contains(v, "~") {
		t.Errorf("long label not clipped:\n%s", v)
	}
}
