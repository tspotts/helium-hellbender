package picker

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
)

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

func TestViewShowsLinesPreviewAndFooter(t *testing.T) {
	m := New(engine, "web1")
	m.Footer = "1 scope is stale"
	v := strings.NewReplacer(hlOn, "", hlOff, "").Replace(m.View(100, 20))
	for _, s := range []string{"> web1.example.com", "10.0.0.5", "192.0.2.5", "prod", "1 scope is stale"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q:\n%s", s, v)
		}
	}
	if strings.Contains(v, "web2") {
		t.Errorf("filtered host shown:\n%s", v)
	}
}

func TestViewPreviewListsSourcesLabelsAliases(t *testing.T) {
	h := model.Host{Name: "x.example.com", Aliases: []string{"x"}, Labels: []string{"group:web"},
		Sources: []model.Provenance{{Source: "gcp", Scope: "proj", Stale: true}}}
	m := New(func(string) []model.Host { return []model.Host{h} }, "")
	v := m.View(100, 20)
	for _, s := range []string{"gcp", "proj", "stale", "group:web", "x"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q:\n%s", s, v)
		}
	}
}

func TestViewListRowsShowOnlyTheFQDN(t *testing.T) {
	m := New(engine, "")
	m.Cursor = 2 // keep the preview off the first rows
	rows := strings.Split(m.View(100, 20), "\n")[2:5]
	for _, r := range rows {
		for _, s := range []string{"10.0.0", "prod", "dev"} {
			if strings.Contains(r, s) {
				t.Errorf("row %q shows %q", r, s)
			}
		}
	}
}

func TestViewPreviewListsAddressesAndPolicy(t *testing.T) {
	h := hosts[0]
	h.Attributes = map[string]string{"chef.policy_group": "stable", "chef.policy_name": "webserver"}
	m := New(func(string) []model.Host { return []model.Host{h} }, "")
	v := m.View(100, 20)
	for _, s := range []string{"environment: prod", "policy group: stable", "policy name:  webserver",
		"internal 10.0.0.5", "external 192.0.2.5"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q:\n%s", s, v)
		}
	}
	if strings.Contains(v, "tab:") {
		t.Errorf("tab hint remains:\n%s", v)
	}
}

func TestViewHighlightsMatchesInListAndPreview(t *testing.T) {
	h := model.Host{Name: "web1.example.com", Aliases: []string{"web1"}}
	m := New(func(string) []model.Host { return []model.Host{h} }, "wb1")
	v := m.View(100, 20)
	// subsequence match on the name, in the list row and again in the preview
	want := hlOn + "w" + hlOff + "e" + hlOn + "b1" + hlOff + ".example.com"
	if strings.Count(v, want) < 2 {
		t.Errorf("name not highlighted in list and preview:\n%q", v)
	}
	if strings.Contains(New(func(string) []model.Host { return []model.Host{h} }, "").View(100, 20), hlOn) {
		t.Error("empty query must not highlight")
	}
}

func TestHighlightNeverCutsEscapeSequences(t *testing.T) {
	got := highlight("abcdef", []bool{true, true, true, true, true, true}, 4)
	if got != hlOn+"abc"+hlOff+"~" {
		t.Errorf("got %q", got)
	}
}

func TestDecodeKeys(t *testing.T) {
	got := DecodeKeys([]byte("a\x7f\r\x1b[A\x1b[B\x03\x1b"))
	want := []Key{{Kind: KeyRune, Rune: 'a'}, {Kind: KeyBackspace}, {Kind: KeyEnter},
		{Kind: KeyUp}, {Kind: KeyDown}, {Kind: KeyCtrlC}, {Kind: KeyEsc}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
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
