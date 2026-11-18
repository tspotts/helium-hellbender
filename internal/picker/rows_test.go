package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// rowsHost is a Host whose one Source stored rows, as a Templated Observation
// does, optionally with Addresses.
func rowsHost(addrs []model.Address, rows ...model.Row) model.Host {
	return model.Host{Name: "x.example.com", Sources: []model.Provenance{{
		Source: "inv", SourceType: "inventory", Scope: "dc1", Name: "x.example.com", Addresses: addrs, Rows: rows,
	}}}
}

func r(label, group string, values ...string) model.Row {
	return model.Row{Label: label, Group: group, Values: values}
}

// tileText is the stripped lines of the one tile of h, drawn wide and tall.
func tileText(t *testing.T, h model.Host) string {
	t.Helper()
	tl := sourceTiles(h)[0]
	m := New(fixedHosts(h), "")
	return ansi.Strip(strings.Join(tileBody(tl, tileWidth(tl), 100, hlOf(m)), "\n"))
}

func TestATileDrawsStoredRowsInConfigOrderWithNoSort(t *testing.T) {
	out := tileText(t, rowsHost(nil, r("zeta", "", "1"), r("Alpha", "", "2"), r("mid", "", "3")))
	z, a, m := strings.Index(out, "zeta"), strings.Index(out, "Alpha"), strings.Index(out, "mid")
	if z < 0 || z >= a || a >= m {
		t.Errorf("want zeta, Alpha, mid in config order:\n%s", out)
	}
}

func TestARowWithSeveralValuesIsOneTileRowJoinedWithCommaSpace(t *testing.T) {
	out := tileText(t, rowsHost(nil, r("roles", "", "web", "db")))
	if !strings.Contains(out, "roles web, db") {
		t.Errorf("want one joined row:\n%s", out)
	}
}

func TestAddressesComeFirstThenRows(t *testing.T) {
	out := tileText(t, rowsHost([]model.Address{{Kind: model.KindInternal, Value: "10.0.0.1"}}, r("zone", "", "a")))
	if i, j := strings.Index(out, "internal 10.0.0.1"), strings.Index(out, "zone a"); i < 0 || j < i {
		t.Errorf("want the Address row before the rows:\n%s", out)
	}
}

func TestRowsOfAGroupDrawInOneNestedBoxAtTheFirstMembersPlaceOneLinePerValue(t *testing.T) {
	out := tileText(t, rowsHost(nil,
		r("before", "", "1"),
		r("db", "database", "orders", "users"),
		r("middle", "", "2"),
		r("tablet_type", "database", "primary"),
		r("after", "", "3"),
	))
	lines := strings.Split(out, "\n")
	idx := func(s string) int { return lineIndex(lines, s) }
	if idx("before") >= idx("database") || idx("database") >= idx("middle") || idx("middle") >= idx("after") {
		t.Fatalf("want the box between before and middle, drawn once:\n%s", out)
	}
	if n := strings.Count(out, "database"); n != 1 {
		t.Errorf("heading drawn %d times:\n%s", n, out)
	}
	for _, want := range []string{"db orders", "db users", "tablet_type primary"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing line %q:\n%s", want, out)
		}
	}
	// the box is nested: its lines sit inside a border, so the heading is above a corner
	if !strings.Contains(out, "╭") || strings.Contains(out, "db orders, users") {
		t.Errorf("want one line per value in a box:\n%s", out)
	}
}

func TestAGroupWithNoValuesIsLeftOut(t *testing.T) {
	out := tileText(t, rowsHost(nil, r("a", "", "1"), r("db", "database")))
	if strings.Contains(out, "database") {
		t.Errorf("empty group drawn:\n%s", out)
	}
}

func TestOverflowCountsARowGroupAsOneRow(t *testing.T) {
	h := rowsHost(nil, r("a", "", "1"), r("b", "", "2"), r("db", "database", "x", "y", "z"), r("tail", "", "4"))
	tl := sourceTiles(h)[0]
	m := New(fixedHosts(h), "")
	// room for a and b only: the group (3 lines in a box) and tail are cut
	body := ansi.Strip(strings.Join(tileBody(tl, tileWidth(tl), 8, hlOf(m)), "\n"))
	if !strings.Contains(body, "+2 more fields") {
		t.Errorf("want +2 more fields (the group counts as one):\n%s", body)
	}
}

func TestAFilterTermHighlightsTheRowItsLabelNamesAndNotTheJoiner(t *testing.T) {
	h := rowsHost(nil, r("Machine type", "", "n2-standard", "e2-small"), r("zone", "", "n2"))
	m := New(func(string) []model.Host { return []model.Host{h} }, "machine_type:n2")
	got := m.View(120, 30)
	// the matched "n2" of the Machine type row is emphasised; zone's "n2" is not
	if strings.Count(got, "n2") != 2 {
		t.Fatalf("setup: want both n2 drawn:\n%s", got)
	}
	hl := hlOf(m)(search.RowField("Machine type", []string{"n2-standard", "e2-small"}), "n2-standard, e2-small", 60)
	plain := hlOf(m)(search.RowField("zone", []string{"n2"}), "n2", 60)
	if hl == ansi.Strip(hl) {
		t.Errorf("Machine type value is not highlighted: %q", hl)
	}
	if plain != ansi.Strip(plain) {
		t.Errorf("zone is highlighted: %q", plain)
	}
}

func TestAnyValueTermHighlightsTheWholeValueOfItsRowAndNotOtherRows(t *testing.T) {
	h := rowsHost(nil, r("env", "", "prod"), r("zone", "", "a"))
	m := New(func(string) []model.Host { return []model.Host{h} }, "env:*")
	hl := hlOf(m)(search.RowField("env", []string{"prod"}), "prod", 60)
	if want := hlOf(New(func(string) []model.Host { return []model.Host{h} }, "env:prod"))(search.RowField("env", []string{"prod"}), "prod", 60); hl != want || hl == ansi.Strip(hl) {
		t.Errorf("env value = %q, want the whole value drawn as env:prod draws it, %q", hl, want)
	}
	if plain := hlOf(m)(search.RowField("zone", []string{"a"}), "a", 60); plain != ansi.Strip(plain) {
		t.Errorf("zone is highlighted: %q", plain)
	}
}

// boxWidths is the width of each nested box's top border in the stripped tile
// lines, trailing padding left out.
func boxWidths(out string) []int {
	var ws []int
	for _, l := range strings.Split(out, "\n") {
		if i := strings.Index(l, "╭"); i >= 0 {
			ws = append(ws, ansi.StringWidth(strings.TrimRight(l[i:], " ")))
		}
	}
	return ws
}

func TestARowGroupIsOnlyAsWideAsItsWidestLineNotTheTile(t *testing.T) {
	out := tileText(t, rowsHost(nil,
		r("a_rather_long_label", "", "a rather long value that makes the tile wide"),
		r("team", "labels", "db"),
		r("env", "labels", "prod"),
	))
	// widest line "team db" or "env prod": 8 cells, plus 4 of border and padding
	if ws := boxWidths(out); len(ws) != 1 || ws[0] != 12 {
		t.Errorf("want one box 12 cells wide, got %v:\n%s", ws, out)
	}
}

func TestEachRowGroupInATileSizesToItsOwnContent(t *testing.T) {
	out := tileText(t, rowsHost(nil,
		r("a_rather_long_label", "", "a rather long value that makes the tile wide"),
		r("k", "one", "v"),
		r("longer_key", "two", "longer_value"),
	))
	if ws := boxWidths(out); len(ws) != 2 || ws[0] != 7 || ws[1] != 27 {
		t.Errorf("want boxes 7 and 27 cells wide, got %v:\n%s", ws, out)
	}
}

func TestARowGroupWithAWrappedPairKeepsTheTilesFullWidth(t *testing.T) {
	long := strings.Repeat("x", 60)
	h := rowsHost(nil, r("k", "", "v"), r("label", "labels", long))
	tl := sourceTiles(h)[0]
	m := New(fixedHosts(h), "")
	w := 30
	out := ansi.Strip(strings.Join(tileBody(tl, w, 100, hlOf(m)), "\n"))
	if ws := boxWidths(out); len(ws) != 1 || ws[0] != w-tileChrome {
		t.Errorf("want one box %d cells wide, got %v:\n%s", w-tileChrome, ws, out)
	}
}
