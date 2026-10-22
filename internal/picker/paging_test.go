package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

func pagingModel(n int) Model {
	var hs []model.Host
	for i := 0; i < n; i++ {
		hs = append(hs, named(fmt.Sprintf("host-%02d", i)))
	}
	return New(fixedHosts(hs...), "")
}

func TestPagingMovesTheSelectionByThePageSize(t *testing.T) {
	for _, c := range []struct {
		name   string
		hosts  int
		cursor int
		key    Key
		want   int
	}{
		{"PgDn a full page", 30, 3, Key{Kind: KeyPageDown, Page: 10}, 13},
		{"PgUp a full page", 30, 13, Key{Kind: KeyPageUp, Page: 10}, 3},
		{"PgDn with less than a page left selects the last", 30, 25, Key{Kind: KeyPageDown, Page: 10}, 29},
		{"PgDn on the last Host stays", 30, 29, Key{Kind: KeyPageDown, Page: 10}, 29},
		{"PgUp on the first page selects the first", 30, 4, Key{Kind: KeyPageUp, Page: 10}, 0},
		{"PgUp on the first Host stays", 30, 0, Key{Kind: KeyPageUp, Page: 10}, 0},
		{"PgDn on an empty list", 0, 0, Key{Kind: KeyPageDown, Page: 10}, 0},
		{"PgUp on an empty list", 0, 0, Key{Kind: KeyPageUp, Page: 10}, 0},
	} {
		m := pagingModel(c.hosts)
		m.Cursor = c.cursor
		got, act := m.Update(c.key)
		if got.Cursor != c.want {
			t.Errorf("%s: Cursor = %d, want %d", c.name, got.Cursor, c.want)
		}
		if act.Kind != ActionNone {
			t.Errorf("%s: paging must not act, got %+v", c.name, act)
		}
	}
}

func TestPagingShowsTheSelectionAndTheNextPageIsContiguous(t *testing.T) {
	const w, h = 80, 8
	m := pagingModel(30)
	m.Options.Layout = settings.LayoutSideBySide
	rows := m.HostListRows(w, h)
	shown := func(m Model) []string {
		var names []string
		for _, l := range strings.Split(strip(m.View(w, h)), "\n") {
			if l = strings.TrimLeft(l, "▌ "); strings.HasPrefix(l, "host-") {
				names = append(names, strings.Fields(l)[0])
			}
		}
		return names
	}
	m.Cursor = rows - 1
	prev := shown(m)
	next, _ := m.Update(Key{Kind: KeyPageDown, Page: m.HostListRows(w, h)})
	cur := shown(next)
	if len(cur) != rows || cur[0] != fmt.Sprintf("host-%02d", rows) {
		t.Fatalf("page after %v = %v", prev, cur)
	}
	if want := fmt.Sprintf("host-%02d", next.Cursor); cur[len(cur)-1] != want {
		t.Errorf("Selection %s is not the bottom row of %v", want, cur)
	}
	back, _ := next.Update(Key{Kind: KeyPageUp, Page: next.HostListRows(w, h)})
	if got := shown(back); strings.Join(got, ",") != strings.Join(prev, ",") {
		t.Errorf("PgUp shows %v, want %v", got, prev)
	}
}
