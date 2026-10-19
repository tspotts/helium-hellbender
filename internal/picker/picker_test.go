package picker

import (
	"reflect"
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

func TestEnterChoosesHostWithDefaultAddress(t *testing.T) {
	m := New(engine, "web1")
	_, act := m.Update(Key{Kind: KeyEnter})
	if act.Kind != ActionChoose || act.Host.Name != "web1.example.com" || act.Addr != "" {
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

func TestTabCyclesAddressForSelectedHost(t *testing.T) {
	m := New(engine, "web1")
	var got []string
	for i := 0; i < 5; i++ {
		_, act := m.Update(Key{Kind: KeyEnter})
		got = append(got, act.Addr)
		m, _ = m.Update(Key{Kind: KeyTab})
	}
	// default, internal, external, name, then back to default
	want := []string{"", "10.0.0.5", "192.0.2.5", "web1.example.com", ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestAddressChoiceIsPerHostAndSurvivesFiltering(t *testing.T) {
	m := New(engine, "web1")
	m, _ = m.Update(Key{Kind: KeyTab})
	m = typeString(m, ".")
	m, _ = m.Update(Key{Kind: KeyBackspace})
	_, act := m.Update(Key{Kind: KeyEnter})
	if act.Addr != "10.0.0.5" {
		t.Errorf("got %q", act.Addr)
	}
	m = New(engine, "web2")
	_, act = m.Update(Key{Kind: KeyEnter})
	if act.Addr != "" {
		t.Errorf("other host leaked %q", act.Addr)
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
