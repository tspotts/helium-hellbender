package picker

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// marks is n marked cells followed by rest unmarked ones.
func marks(n, rest int) []bool {
	out := make([]bool, n+rest)
	for i := range n {
		out[i] = true
	}
	return out
}

// row is a tile row as drawn: the dim label, a space, the value with its marks.
func row(m Model, label, value string, marks []bool) string {
	return dimStyle.Render(label) + " " + m.highlight(value, marks, 40)
}

func TestFilterTermMarksTheMatchedValueInAHostListRow(t *testing.T) {
	withColor(t)
	m := New(fixedHosts(named("web-01.example.com")), "name:web")
	want := m.highlight("web-01.example.com", marks(3, len("-01.example.com")), 100)
	if want == "web-01.example.com" {
		t.Fatal("test cannot see a mark")
	}
	inBothLayouts(t, func(t *testing.T, l settings.Layout) {
		m.Options.Layout = l
		if v := m.View(120, 40); strings.Count(v, want) != 1 { // the Host list row, and nowhere else
			t.Errorf("want the name marked once, in its Host list row:\n%s", v)
		}
	})
}

func TestFilterTermMarksOnlyTheFieldItsKeyMatchesInASourceTile(t *testing.T) {
	withColor(t)
	h := tiledHost()
	h.Sources[0].Attributes["note"] = model.Values{"improve"} // contains "pro", but its key is not "environment"
	m := New(fixedHosts(h), "environment:pro")
	v := m.View(100, 40)
	for _, want := range []string{
		row(m, "environment", "prod", marks(3, 1)),
		row(m, "environment", "production", marks(3, 7)),
		row(m, "note", "improve", marks(0, 7)),
	} {
		if !strings.Contains(v, want) {
			t.Errorf("want %q in:\n%s", want, v)
		}
	}
}

func TestFilterTermMarksAnAddressAndALabelInATile(t *testing.T) {
	withColor(t)
	for _, c := range []struct{ name, query, want string }{
		{"address", "addr:0.0.9", row(New(fixedHosts(), ""), "internal", "10.0.0.9", append(marks(0, 3), marks(5, 0)...))},
		{"label value", "team:stor", "team=" + New(fixedHosts(), "").highlight("storage", marks(4, 3), 40)},
	} {
		if v := New(fixedHosts(tiledHost()), c.query).View(100, 40); !strings.Contains(v, c.want) {
			t.Errorf("%s: want %q in:\n%s", c.name, c.want, v)
		}
	}
}

func TestFreeTermsStillMarkOnlyTheirOwnMatchesWhenAFilterIsPresent(t *testing.T) {
	withColor(t)
	m := New(fixedHosts(named("web-01.example.com")), "web team:zzz")
	if want := m.highlight("web-01.example.com", marks(3, len("-01.example.com")), 100); !strings.Contains(m.View(120, 40), want) {
		t.Errorf("free term not marked:\n%s", m.View(120, 40))
	}
}

func TestFilterTermMarksTheMatchedValueInARelbaseTilesNestedBox(t *testing.T) {
	withColor(t)
	m := New(fixedHosts(relbaseHost()), "db:orders")
	want := "db=" + m.highlight("orders", marks(6, 0), 40)
	if v := m.View(100, 40); !strings.Contains(v, want) {
		t.Errorf("want %q in:\n%s", want, v)
	}
	if v := m.View(100, 40); strings.Contains(v, "db="+m.highlight("users", marks(5, 0), 40)) {
		t.Errorf("a value the term does not match is marked:\n%s", v)
	}
}
