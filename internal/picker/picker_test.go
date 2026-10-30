package picker

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// envSource is one Source reporting an environment Attribute.
func envSource(env string) []model.Provenance {
	return []model.Provenance{{Source: "inv", SourceType: "inventory", Scope: "s", Rows: modeltest.AttrRows(map[string]model.Values{"environment": {env}})}}
}

var hosts = []model.Host{
	{Name: "web1.example.com", Addresses: []model.Address{
		{Kind: model.KindInternal, Value: "10.0.0.5"}, {Kind: model.KindExternal, Value: "192.0.2.5"}},
		Sources: envSource("prod")},
	{Name: "app2.example.com", Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.6"}}, Sources: envSource("dev")},
	{Name: "db1.example.com", Sources: envSource("prod")},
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

func TestPastedNewlineBecomesASpaceAndCaretFollowsIt(t *testing.T) {
	m := typeString(New(engine, ""), "web1\napp2")
	if m.Query != "web1 app2" || m.Caret != 9 {
		t.Fatalf("Query=%q Caret=%d", m.Query, m.Caret)
	}
}

func TestTabAndCarriageReturnBecomeASpace(t *testing.T) {
	m := typeString(New(engine, ""), "a\tb\rc")
	if m.Query != "a b c" || m.Caret != 5 {
		t.Fatalf("Query=%q Caret=%d", m.Query, m.Caret)
	}
}

func TestOtherControlCharactersAreDropped(t *testing.T) {
	m := typeString(New(engine, "ab"), "\x1b\x00")
	if m.Query != "ab" || m.Caret != 2 {
		t.Fatalf("Query=%q Caret=%d", m.Query, m.Caret)
	}
}

func TestPasteInTheMiddleInsertsAtCaretAndLeavesCaretAfterIt(t *testing.T) {
	m := New(engine, "ad")
	m.Caret = 1
	m = typeString(m, "b\x1b\nc")
	if m.Query != "ab cd" || m.Caret != 4 {
		t.Fatalf("Query=%q Caret=%d", m.Query, m.Caret)
	}
}

func TestTypingFiltersWithSameEngineAsSearch(t *testing.T) {
	m := New(engine, "")
	if len(m.Matches) != 3 {
		t.Fatalf("bare picker should list all Hosts: %v", names(m.Matches))
	}
	m = typeString(m, "web environment:prod")
	if want := names(engine("web environment:prod")); !reflect.DeepEqual(names(m.Matches), want) {
		t.Errorf("picker %v, search %v", names(m.Matches), want)
	}
	m, _ = m.Update(Key{Kind: KeyBackspace})
	if m.Query != "web environment:pro" {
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

// tiledHost is a Host two Sources report on, each with its own Attributes.
func tiledHost() model.Host {
	chef := model.Provenance{Source: "chef", SourceType: "chef", Scope: "chef.example.com",
		Rows: modeltest.AttrRows(map[string]model.Values{"policy_group": {"stable"}, "last_run": {"4m ago"}, "environment": {"prod"}})}
	gcp := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj", Stale: true,
		Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.9"}},
		Rows:      modeltest.RowsOf(map[string]model.Values{"zone": {"us-central1-a"}, "os": {"debian-12"}, "environment": {"production"}}, "team=storage", "cluster=db")}
	return model.Host{Name: "x.example.com", Sources: []model.Provenance{chef, gcp}}
}

func TestSourceTilesShowEveryAttributeOfTheirOwnSource(t *testing.T) {
	tiles := sourceTiles(tiledHost())
	if len(tiles) != 2 || tiles[0].Source != "chef" || tiles[1].Source != "gcp" {
		t.Fatalf("tiles %+v", tiles)
	}
	if !tiles[1].Stale || tiles[0].Stale {
		t.Errorf("stale flags %v %v", tiles[0].Stale, tiles[1].Stale)
	}
	want0 := []tileRow{
		{Field: "environment", Value: "prod"},
		{Field: "last_run", Value: "4m ago"},
		{Field: "policy_group", Value: "stable"},
	}
	if !reflect.DeepEqual(tiles[0].Rows, want0) {
		t.Errorf("chef rows %+v", tiles[0].Rows)
	}
	want1 := []tileRow{
		{Field: "internal", Value: "10.0.0.9", Address: true}, // addresses and labels of every Source are on the Host
		{Field: "environment", Value: "production"},           // a value another Source reports differently stays as collected
		{Field: "os", Value: "debian-12"},
		{Field: "zone", Value: "us-central1-a"},
		{Field: "labels", Pairs: [][2]string{{"team", "storage"}, {"cluster", "db"}}, Boxed: true}, // one grouped row, a key and a value per label, below every Attribute
	}
	if !reflect.DeepEqual(tiles[1].Rows, want1) {
		t.Errorf("gcp rows %+v", tiles[1].Rows)
	}
}

func TestSourceTilesSortAttributesAlphabeticallyIgnoringCase(t *testing.T) {
	h := model.Host{Name: "x", Sources: []model.Provenance{{Source: "s", Scope: "sc",
		Rows: modeltest.AttrRows(map[string]model.Values{"Zone": {"z"}, "apple": {"a"}, "Banana": {"b"}, "cherry": {"c"}})}}}
	var got []string
	for _, r := range sourceTiles(h)[0].Rows {
		got = append(got, r.Field)
	}
	if want := []string{"apple", "Banana", "cherry", "Zone"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

func TestSourceTilesRepeatAnAttributeEverySourceReports(t *testing.T) {
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{
		{Source: "s0", Scope: "sc", Rows: modeltest.AttrRows(map[string]model.Values{"k": {"a"}})},
		{Source: "s1", Scope: "sc", Rows: modeltest.AttrRows(map[string]model.Values{"k": {"b"}})},
		{Source: "s2", Scope: "sc"},
	}}
	tiles := sourceTiles(h)
	if !reflect.DeepEqual(tiles[0].Rows, []tileRow{{Field: "k", Value: "a"}}) ||
		!reflect.DeepEqual(tiles[1].Rows, []tileRow{{Field: "k", Value: "b"}}) || len(tiles[2].Rows) != 0 {
		t.Errorf("rows %+v / %+v / %+v", tiles[0].Rows, tiles[1].Rows, tiles[2].Rows)
	}
}

// A Relbase or inventory Observation carries a name Address holding its own
// name. It is the Observation's name, which the Host already carries as its
// name or an alias, not an address worth a Tile row, so the tile leaves it
// out. A name Address that differs from the Observation's name still shows.
func TestSourceTilesOmitANameAddressThatRepeatsTheObservationName(t *testing.T) {
	h := model.Host{Name: "db1.example.com", Sources: []model.Provenance{
		{Source: "relbase", SourceType: "relbase", Scope: "relbase", Name: "db1.example.com",
			Addresses: []model.Address{{Kind: model.KindName, Value: "db1.example.com"}},
			Rows:      modeltest.AttrRows(map[string]model.Values{"side": {"A"}})},
		{Source: "inv", SourceType: "inventory", Scope: "a.ini", Name: "db1",
			Addresses: []model.Address{{Kind: model.KindName, Value: "db1.example.com"}}},
	}}
	tiles := sourceTiles(h)
	if want := []tileRow{{Field: "side", Value: "A"}}; !reflect.DeepEqual(tiles[0].Rows, want) {
		t.Errorf("relbase rows %+v, want %+v", tiles[0].Rows, want)
	}
	if want := []tileRow{{Field: "name", Value: "db1.example.com", Address: true}}; !reflect.DeepEqual(tiles[1].Rows, want) {
		t.Errorf("inventory rows %+v, want %+v", tiles[1].Rows, want)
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
	if strings.Contains(v, "app2") {
		t.Errorf("filtered host shown:\n%s", v)
	}
}

func TestViewKeepsAddressesAndLabelsInsideTheirTile(t *testing.T) {
	v := strip(New(fixedHosts(tiledHost()), "").View(120, 30))
	above, tiles, _ := strings.Cut(v, "╭")
	for _, s := range []string{"10.0.0.9", "team storage"} {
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
	for _, s := range []string{"CHEF", "GCP", "STALE",
		"stable", "4m ago", "us-central1-a", "debian-12", "production"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q:\n%s", s, v)
		}
	}
	if strings.Count(v, "STALE") != 1 {
		t.Errorf("only the stale Source's tile is badged:\n%s", v)
	}
	if strings.Count(v, "╭") != 3 { // two Source tiles plus gcp's labels Row group
		t.Errorf("want two tiles and a Row group:\n%s", v)
	}
}

func TestViewRowsArePlainWithNoMarksOrLegend(t *testing.T) {
	v := strip(New(fixedHosts(tiledHost()), "").View(120, 30))
	for _, s := range []string{"★", "·", "value this Host uses", "overrode"} {
		if strings.Contains(v, s) {
			t.Errorf("view has %q:\n%s", s, v)
		}
	}
	for _, s := range []string{"environment prod", "gcp.os debian-12", "os debian-12"} {
		if strings.Contains(v, s) {
			return
		}
	}
	t.Errorf("rows are not plain label-value pairs:\n%s", v)
}

func TestViewSummarisesTilesThatDoNotFit(t *testing.T) {
	h := model.Host{Name: "x.example.com"}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		h.Sources = append(h.Sources, model.Provenance{Source: n, Scope: "sc", Rows: modeltest.AttrRows(map[string]model.Values{"k": {strings.Repeat("s", 30) + n}})})
	}
	// Each tile is capped at about half the width, so two fit per strip; the
	// 14 lines of tile budget hold two strips of 5, and the 4 left are under
	// the minimum tile height.
	v := strip(New(fixedHosts(h), "").View(80, 19))
	if !strings.Contains(v, "+1 more sources") {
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
	m.Cursor = 2 // the three preferred Host list rows, with the Selection last
	rows := strings.Split(strip(m.View(100, 24)), "\n")[2:5]
	for _, r := range rows {
		for _, s := range []string{"10.0.0", "prod", "dev"} {
			if strings.Contains(r, s) {
				t.Errorf("row %q shows %q", r, s)
			}
		}
	}
}

func TestViewHighlightsAFreeTermInTheHostListRow(t *testing.T) {
	h := model.Host{Name: "web1.example.com", Aliases: []string{"web1"}}
	v := New(fixedHosts(h), "wb1").View(100, 24)
	// subsequence match on the name, in the Host list row and nowhere else
	want := hlStyle.Render("w") + "e" + hlStyle.Render("b1") + ".example.com"
	if n := strings.Count(v, want); n != 1 {
		t.Errorf("name highlighted %d times, want once, in the Host list row:\n%q", n, v)
	}
	if strings.Contains(New(fixedHosts(h), "").View(100, 24), hlStyle.Render("w")) {
		t.Error("empty query must not highlight")
	}
}

func TestHighlightClipsBeforeStyling(t *testing.T) {
	got := highlight("abcdef", []bool{true, true, true, true, true, true}, 4, settings.HighlightUnderline, 0)
	if got != hlStyle.Render("abc")+"~" {
		t.Errorf("got %q", got)
	}
}

func TestKeyFromMsg(t *testing.T) {
	for _, c := range []struct {
		msg  tea.KeyPressMsg
		want Key
		ok   bool
	}{
		{tea.KeyPressMsg{Text: "a"}, Key{Kind: KeyRune, Rune: 'a'}, true},
		{tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, Key{Kind: KeyRune, Rune: ' '}, true},
		{tea.KeyPressMsg{Code: tea.KeyBackspace}, Key{Kind: KeyBackspace}, true},
		{tea.KeyPressMsg{Code: tea.KeyEnter}, Key{Kind: KeyEnter}, true},
		{tea.KeyPressMsg{Code: tea.KeyUp}, Key{Kind: KeyUp}, true},
		{tea.KeyPressMsg{Code: tea.KeyDown}, Key{Kind: KeyDown}, true},
		{tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}, Key{Kind: KeyUp}, true},
		{tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}, Key{Kind: KeyDown}, true},
		{tea.KeyPressMsg{Code: tea.KeyEscape}, Key{Kind: KeyEsc}, true},
		{tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, Key{Kind: KeyCtrlC}, true},
		{tea.KeyPressMsg{Code: tea.KeyLeft}, Key{Kind: KeyLeft}, true},
		{tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl}, Key{Kind: KeyLeft}, true},
		{tea.KeyPressMsg{Code: tea.KeyRight}, Key{Kind: KeyRight}, true},
		{tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}, Key{Kind: KeyRight}, true},
		{tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}, Key{Kind: KeyHome}, true},
		{tea.KeyPressMsg{Code: tea.KeyHome}, Key{Kind: KeyHome}, true},
		{tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}, Key{Kind: KeyEnd}, true},
		{tea.KeyPressMsg{Code: tea.KeyEnd}, Key{Kind: KeyEnd}, true},
		{tea.KeyPressMsg{Code: tea.KeyDelete}, Key{Kind: KeyDelete}, true},
		{tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, Key{Kind: KeyDelete}, true},
		{tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}, Key{Kind: KeyDeleteWord}, true},
		{tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}, Key{Kind: KeyDeleteToStart}, true},
		{tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}, Key{Kind: KeyDeleteToEnd}, true},
		{tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt}, Key{Kind: KeyWordLeft}, true},
		{tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModAlt}, Key{Kind: KeyWordRight}, true},
		{tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModCtrl}, Key{Kind: KeyWordLeft}, true},
		{tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModCtrl}, Key{Kind: KeyWordRight}, true},
		{tea.KeyPressMsg{Code: 'b', Mod: tea.ModAlt}, Key{Kind: KeyWordLeft}, true},
		{tea.KeyPressMsg{Code: 'f', Mod: tea.ModAlt}, Key{Kind: KeyWordRight}, true},
		{tea.KeyPressMsg{Code: 'x', Mod: tea.ModAlt}, Key{}, false},
		{tea.KeyPressMsg{Code: tea.KeyPgUp}, Key{Kind: KeyPageUp}, true},
		{tea.KeyPressMsg{Code: tea.KeyPgDown}, Key{Kind: KeyPageDown}, true},
		{tea.KeyPressMsg{Code: tea.KeyTab}, Key{Kind: KeyTab}, true},
		{tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, Key{Kind: KeyShiftTab}, true},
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
	labels := []string{"cluster=countercache", "cost_center=syseng", "team=storage"}
	g := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj", Rows: modeltest.LabelRows(labels...)}
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{g, {Source: "chef", SourceType: "chef", Scope: "c"}}}
	v := strip(New(fixedHosts(h), "").View(60, 40))
	if strings.Count(v, "labels") != 1 || strings.Contains(v, "label ") {
		t.Errorf("want one 'labels' heading:\n%s", v)
	}
	for _, l := range labels {
		k, val, _ := strings.Cut(l, "=")
		if !strings.Contains(v, k+" "+val) { // a key and a value, never cut
			t.Errorf("label %q cut or missing:\n%s", l, v)
		}
	}
	if strings.Contains(v, "=") {
		t.Errorf("a label is a key and a value, not key=value:\n%s", v)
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
	if !strings.Contains(v, dimStyle.Render("team")+" "+hlStyle.Render("storage")) {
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
	p.Update(tea.KeyPressMsg{Text: "w"})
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
		if strings.Contains(line, "team storage") {
			in = strings.Count(line, "│") >= 4 // outer tile edge plus the Row group's own edges
		}
	}
	if !in {
		t.Errorf("labels are not inside a nested box:\n%s", v)
	}
}

func TestViewListsEachLabelOnItsOwnLine(t *testing.T) {
	labels := []string{"a=1", "b=2", "c=3"}
	g := model.Provenance{Source: "gcp", SourceType: "gcp", Scope: "proj", Rows: modeltest.LabelRows(labels...)}
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{g}}
	v := strip(New(fixedHosts(h), "").View(100, 40))
	shown := map[string]string{"a=1": "a 1", "b=2": "b 2", "c=3": "c 3"}
	for _, l := range labels {
		n := 0
		for _, line := range strings.Split(v, "\n") {
			if strings.Contains(line, shown[l]) {
				n++
				for _, other := range labels {
					if other != l && strings.Contains(line, shown[other]) {
						t.Errorf("labels %q and %q share a line:\n%s", l, other, v)
					}
				}
			}
		}
		if n != 1 {
			t.Errorf("label %q on %d lines:\n%s", l, n, v)
		}
	}
	if strings.Contains(v, "a 1,") {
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
		Rows: modeltest.LabelRows("k=" + strings.Repeat("v", 80))}
	h := model.Host{Name: "x.example.com", Sources: []model.Provenance{g}}
	v := strip(New(fixedHosts(h), "").View(50, 30))
	for _, line := range strings.Split(v, "\n") {
		if strings.Contains(line, "│") && utf8.RuneCountInString(line) > 50 { // tile lines; nothing else draws a box
			t.Errorf("line wider than the terminal: %q", line)
		}
	}
	if !strings.Contains(v, "~") {
		t.Errorf("long label not clipped:\n%s", v)
	}
}

func press(m Model, kinds ...KeyKind) Model {
	for _, k := range kinds {
		m, _ = m.Update(Key{Kind: k})
	}
	return m
}

func TestQueryOpensWithCaretAtItsEnd(t *testing.T) {
	if got := New(engine, "wéb").Caret; got != 3 {
		t.Errorf("caret %d, want 3", got)
	}
}

func TestLeftRightMoveCaretAndStopAtEdges(t *testing.T) {
	m := New(engine, "ab")
	m = press(m, KeyRight)
	if m.Caret != 2 {
		t.Errorf("right at end: caret %d", m.Caret)
	}
	m = press(m, KeyLeft)
	if m.Caret != 1 {
		t.Errorf("left: caret %d", m.Caret)
	}
	m = press(m, KeyLeft, KeyLeft, KeyLeft)
	if m.Caret != 0 {
		t.Errorf("left at start: caret %d", m.Caret)
	}
	if got := press(New(engine, ""), KeyLeft, KeyRight, KeyDelete, KeyBackspace); got.Caret != 0 || got.Query != "" {
		t.Errorf("empty query: %q at %d", got.Query, got.Caret)
	}
}

func TestHomeAndEndJumpToTheEdges(t *testing.T) {
	m := press(New(engine, "web1"), KeyHome)
	if m.Caret != 0 {
		t.Errorf("home: caret %d", m.Caret)
	}
	if m = press(m, KeyEnd); m.Caret != 4 {
		t.Errorf("end: caret %d", m.Caret)
	}
}

func TestTypingInsertsAtCaretAndRefilters(t *testing.T) {
	m := press(New(engine, "web"), KeyLeft, KeyLeft, KeyLeft)
	m = typeString(m, "d")
	if m.Query != "dweb" || m.Caret != 1 {
		t.Errorf("got %q at %d", m.Query, m.Caret)
	}
	if !reflect.DeepEqual(names(m.Matches), names(engine("dweb"))) {
		t.Errorf("matches %v", names(m.Matches))
	}
	m = press(New(engine, "wb"), KeyLeft)
	if m = typeString(m, "é"); m.Query != "wéb" || m.Caret != 2 {
		t.Errorf("multi-byte insert: %q at %d", m.Query, m.Caret)
	}
}

func TestBackspaceAndDeleteWorkAtCaret(t *testing.T) {
	m := press(New(engine, "wéeb"), KeyLeft, KeyLeft, KeyBackspace)
	if m.Query != "web" || m.Caret != 1 {
		t.Errorf("backspace: %q at %d", m.Query, m.Caret)
	}
	if m = press(m, KeyDelete); m.Query != "wb" || m.Caret != 1 {
		t.Errorf("delete: %q at %d", m.Query, m.Caret)
	}
	if m = press(m, KeyEnd, KeyDelete); m.Query != "wb" {
		t.Errorf("delete at end: %q", m.Query)
	}
	if m = press(m, KeyHome, KeyBackspace); m.Query != "wb" || m.Caret != 0 {
		t.Errorf("backspace at start: %q at %d", m.Query, m.Caret)
	}
	if got := press(New(engine, "prod"), KeyHome, KeyDelete); !reflect.DeepEqual(names(got.Matches), names(engine("rod"))) {
		t.Errorf("matches not refreshed: %v", names(got.Matches))
	}
}

func TestLineAndWordDeletions(t *testing.T) {
	for _, c := range []struct {
		name  string
		query string
		back  int // Left presses before the edit
		key   KeyKind
		want  string
		caret int
	}{
		{"ctrl-w drops the word before the caret", "env:prod web", 0, KeyDeleteWord, "env:prod ", 9},
		{"ctrl-w skips spaces first", "web  ", 0, KeyDeleteWord, "", 0},
		{"ctrl-w mid-word keeps the rest", "web1 db", 1, KeyDeleteWord, "web1 b", 5},
		{"ctrl-w at start does nothing", "web", 3, KeyDeleteWord, "web", 0},
		{"ctrl-u clears before the caret", "web db", 2, KeyDeleteToStart, "db", 0},
		{"ctrl-k clears after the caret", "web db", 2, KeyDeleteToEnd, "web ", 4},
	} {
		m := New(engine, c.query)
		for i := 0; i < c.back; i++ {
			m = press(m, KeyLeft)
		}
		m = press(m, c.key)
		if m.Query != c.want || m.Caret != c.caret {
			t.Errorf("%s: got %q at %d, want %q at %d", c.name, m.Query, m.Caret, c.want, c.caret)
		}
		if !reflect.DeepEqual(names(m.Matches), names(engine(c.want))) {
			t.Errorf("%s: matches not refreshed", c.name)
		}
	}
}

func TestWordMovesStopAtWordEdges(t *testing.T) {
	m := New(engine, "env:prod  web")
	for _, want := range []int{10, 4, 0, 0} {
		if m = press(m, KeyWordLeft); m.Caret != want {
			t.Errorf("word left: caret %d, want %d", m.Caret, want)
		}
	}
	for _, want := range []int{3, 8, 13, 13} {
		if m = press(m, KeyWordRight); m.Caret != want {
			t.Errorf("word right: caret %d, want %d", m.Caret, want)
		}
	}
}

func TestWordMovesStepThroughPunctuation(t *testing.T) {
	const q = "chef-role=web env:prod"
	m := New(engine, q)
	for _, want := range []int{18, 14, 10, 5, 0, 0} {
		if m = press(m, KeyWordLeft); m.Caret != want {
			t.Errorf("word left: caret %d, want %d", m.Caret, want)
		}
	}
	for _, want := range []int{4, 9, 13, 17, 22, 22} {
		if m = press(m, KeyWordRight); m.Caret != want {
			t.Errorf("word right: caret %d, want %d", m.Caret, want)
		}
	}
}

func TestWordMovesCountNonASCIILettersAndDigits(t *testing.T) {
	m := press(New(engine, "café 2é"), KeyWordLeft)
	if m.Caret != 5 {
		t.Errorf("word left over 2é: caret %d, want 5", m.Caret)
	}
	if m = press(m, KeyWordLeft); m.Caret != 0 {
		t.Errorf("word left over café: caret %d, want 0", m.Caret)
	}
	if m = press(m, KeyWordRight); m.Caret != 4 {
		t.Errorf("word right over café: caret %d, want 4", m.Caret)
	}
}

func TestWordMovesSurviveEdgePunctuationAndSpaces(t *testing.T) {
	for _, q := range []string{"", "   ", ":::", "::a::", "  a--b  "} {
		m := New(engine, q)
		for i := 0; i < 8; i++ {
			m = press(m, KeyWordLeft)
		}
		if m.Caret != 0 {
			t.Errorf("%q: word left ended at %d, want 0", q, m.Caret)
		}
		for i := 0; i < 8; i++ {
			m = press(m, KeyWordRight)
		}
		if want := len([]rune(q)); m.Caret != want {
			t.Errorf("%q: word right ended at %d, want %d", q, m.Caret, want)
		}
	}
}

func TestCtrlWDeletesWholeTermsOnePressAtATime(t *testing.T) {
	m := press(New(engine, "chef-role=web env:prod"), KeyDeleteWord)
	if m.Query != "chef-role=web " {
		t.Errorf("first ctrl-w: %q", m.Query)
	}
	if m = press(m, KeyDeleteWord); m.Query != "" {
		t.Errorf("second ctrl-w: %q", m.Query)
	}
}

func TestUpDownStillMoveTheSelectionNotTheCaret(t *testing.T) {
	m := press(New(engine, "example"), KeyHome, KeyDown)
	if m.Cursor != 1 || m.Caret != 0 {
		t.Errorf("cursor %d caret %d", m.Cursor, m.Caret)
	}
}

// caretLine renders the prompt line with the caret on and returns the text
// before and under the caret cell (the reverse-video cell).
func caretLine(m Model, width int) (before, under string) {
	m.CaretOn = true
	line := strings.Split(m.View(width, 24), "\n")[0]
	rev := lipgloss.NewStyle().Reverse(true).Render("X")
	open := rev[:strings.Index(rev, "X")]
	i := strings.Index(line, open)
	if i < 0 {
		return strip(line), "<none>"
	}
	rest := line[i+len(open):]
	j := strings.Index(rest, rev[strings.Index(rev, "X")+1:])
	return strip(line[:i]), rest[:j]
}

func TestViewDrawsCaretOnTheCharacterItIsOn(t *testing.T) {
	m := press(New(engine, "web"), KeyLeft, KeyLeft)
	before, under := caretLine(m, 80)
	if before != "❯ w" || under != "e" {
		t.Errorf("before %q under %q", before, under)
	}
	m = press(New(engine, "wéb"), KeyEnd)
	if before, under = caretLine(m, 80); before != "❯ wéb" || under != " " {
		t.Errorf("at end: before %q under %q", before, under)
	}
}

func TestViewWindowAlwaysContainsTheCaret(t *testing.T) {
	q := "abcdefghijklmnopqrstuvwxyz0123456789"
	for _, back := range []int{0, 5, 36} {
		m := New(engine, q)
		for i := 0; i < back; i++ {
			m = press(m, KeyLeft)
		}
		before, under := caretLine(m, 20)
		if under == "<none>" || under == "" {
			t.Fatalf("back %d: caret not drawn", back)
		}
		if got := len([]rune(strip(strings.Split(m.View(20, 24), "\n")[0]))); got > 20 {
			t.Errorf("back %d: prompt line is %d cells wide", back, got)
		}
		_ = before
		want := " "
		if back > 0 {
			want = string([]rune(q)[len(q)-back])
		}
		if under != want {
			t.Errorf("back %d: caret over %q, want %q", back, under, want)
		}
	}
}

func TestTileRowLabelsDrawTheStoredKeyWhateverTheSourceIsCalled(t *testing.T) {
	attrs := map[string]model.Values{"policy_name": {"web"}, "chef.note": {"kept"}}
	label := func(source string) []string {
		h := model.Host{Name: "x", Sources: []model.Provenance{{Source: source, SourceType: "chef", Rows: modeltest.AttrRows(attrs)}}}
		m := New(fixedHosts(h), "")
		v := strip(m.View(100, 40))
		var got []string
		for _, want := range []string{"policy_name", "chef.note"} {
			if strings.Contains(v, want) {
				got = append(got, want)
			}
		}
		return got
	}
	for _, source := range []string{"chef", "prod-chef"} {
		if got := label(source); !reflect.DeepEqual(got, []string{"policy_name", "chef.note"}) {
			t.Errorf("Source %q draws %v, want both keys as stored", source, got)
		}
	}
}

func TestViewDrawsAMultiValuedAttributeAsOneRowAndGivesNoLabelsGroupToANonGCPTile(t *testing.T) {
	h := model.Host{Name: "web1", Sources: []model.Provenance{{Source: "inv", SourceType: "inventory", Scope: "s",
		Rows: modeltest.AttrRows(map[string]model.Values{"group": {"edge", "web"}, "ansible_user": {"deploy"}})}}}
	v := strip(New(fixedHosts(h), "").View(120, 30))
	if !strings.Contains(v, "group edge, web") {
		t.Errorf("want one group row holding both values:\n%s", v)
	}
	if strings.Contains(v, "labels") || strings.Count(v, "╭") != 1 {
		t.Errorf("a tile with no Labels draws no Row group:\n%s", v)
	}
}

func relbaseHost() model.Host {
	return model.Host{Name: "db1", Sources: []model.Provenance{{Source: "relbase", SourceType: "relbase", Scope: "relbase",
		Rows: modeltest.GroupedRows(map[string]model.Values{"db": {"orders", "users"}, "keyrange": {"-55"}, "tablet_type": {"master"}, "side": {"A"}},
			"database", "db", "keyrange", "tablet_type")}}}
}

func TestRelbaseTileGroupsDBKeyrangeAndTabletTypeInANestedBox(t *testing.T) {
	v := strip(New(fixedHosts(relbaseHost()), "").View(120, 30))
	if strings.Count(v, "╭") != 2 { // the tile and the nested box
		t.Errorf("want the tile and one nested box:\n%s", v)
	}
	if strings.Count(v, "database") != 1 || strings.Contains(v, "labels") {
		t.Errorf("want one 'database' heading and no 'labels':\n%s", v)
	}
	// One line per value, in key order, inside the box and below the heading.
	_, box, _ := strings.Cut(v, "database")
	last := -1
	for _, line := range []string{"db orders", "db users", "keyrange -55", "tablet_type master"} {
		at := strings.Index(box, line)
		if at <= last {
			t.Errorf("%q missing or out of order after the heading:\n%s", line, v)
		}
		last = at
	}
	// What is not in the box stays an ordinary row, above the box, and nothing
	// is drawn twice.
	if at := strings.Index(v, "side A"); at < 0 || at > strings.Index(v, "database") {
		t.Errorf("want side as an ordinary row above the box:\n%s", v)
	}
	for _, once := range []string{"db orders", "keyrange -55", "tablet_type master"} {
		if n := strings.Count(v, once); n != 1 {
			t.Errorf("%q is drawn %d times, want once (in the box):\n%s", once, n, v)
		}
	}
	if strings.Contains(v, "=") {
		t.Errorf("a grouped Attribute is a key and a value, not key=value:\n%s", v)
	}
}
