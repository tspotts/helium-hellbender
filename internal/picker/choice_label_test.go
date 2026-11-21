package picker

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

// The "$" of a value Choice is what makes it exact, not something to read: the
// box, its footer and the Match count show the value, and the "$" appears in
// the Query only once the Choice is taken.
func TestTheBoxHidesTheDollarOfAValueChoiceUntilItIsTaken(t *testing.T) {
	hs := []model.Host{regionHost(1, "prod"), regionHost(2, "preprod")}
	m := press(completing(hs, "region:"), KeyTab)
	for _, height := range []int{boxLineMinHeight, boxMinHeight - 1, boxMinHeight, 24} {
		if view := strip(m.View(80, height)); strings.Contains(view, "$") {
			t.Errorf("height %d draws a $ before a Choice is taken:\n%s", height, view)
		}
	}
	if got := strings.Join(boxLines(m, 80, 24), "\n"); !strings.Contains(got, "preprod") || !strings.Contains(got, "region:preprod · 1 host") {
		t.Fatalf("the box lost the value or its footer:\n%s", got)
	}
	m = press(m, KeyEnter)
	if m.Query != "region:preprod$ " {
		t.Fatalf("Query=%q, want the taken Choice to carry its $", m.Query)
	}
}

// A value that ends in "$" itself is offered with one more, so the box shows
// the value as it is: one "$".
func TestTheBoxHidesOnlyTheExactDollarOfAValueEndingInOne(t *testing.T) {
	hs := []model.Host{regionHost(1, "ab"), regionHost(2, "ab$")}
	m := press(completing(hs, "region:a"), KeyTab)
	if got := choices(m); len(got) != 2 || got[1] != "region:ab$$" {
		t.Fatalf("choices %v", got)
	}
	if got := strings.Join(boxLines(m, 80, 24), "\n"); !strings.Contains(got, "ab$") || strings.Contains(got, "ab$$") {
		t.Fatalf("the box should show ab and ab$:\n%s", got)
	}
}

// The literal "*" value is the Choice key:*$; without its "$" it would read as
// the any-value Term, so it keeps it.
func TestTheLiteralStarChoiceKeepsItsDollar(t *testing.T) {
	h := model.Host{Name: "host-01", Sources: []model.Provenance{{
		Source: "inv", SourceType: "inventory", Scope: "s",
		Rows: modeltest.AttrRows(map[string]model.Values{"region": {"*"}})}}}
	m := press(completing([]model.Host{h, regionHost(2, "east")}, "region:"), KeyTab)
	view := strings.Join(boxLines(m, 80, 24), "\n")
	if !strings.Contains(view, "*$") || !strings.Contains(view, "east") || strings.Contains(view, "east$") {
		t.Fatalf("the box should show *$ and east:\n%s", view)
	}
}

// "*" only matters when typed: a negated key completes to its step like a
// positive one, and then offers the values.
func TestANegatedKeyCompletesAndOffersItsValues(t *testing.T) {
	hs := []model.Host{regionHost(1, "prod"), regionHost(2, "preprod")}
	m := press(completing(hs, "!regiona"), KeyTab)
	if m.Query != "!regional_tier:" || !m.complete.open {
		t.Fatalf("!regiona: Query=%q open=%v", m.Query, m.complete.open)
	}
	m = press(completing(hs, "!reg"), KeyTab)
	if !m.complete.open || len(m.complete.cands) < 2 || m.Query != "!region" {
		t.Fatalf("!reg: open=%v Query=%q choices=%v", m.complete.open, m.Query, choices(m))
	}
	for _, c := range choices(m) {
		if strings.HasSuffix(c, "*") {
			t.Errorf("offers %q", c)
		}
	}
	m = press(completing(hs, "!region:"), KeyTab)
	if got := choices(m); len(got) != 2 || got[0] != "!region:preprod$" {
		t.Fatalf("!region: offered %v", got)
	}
	if view := strip(m.View(80, 24)); strings.Contains(view, "$") {
		t.Fatalf("a negated value Choice draws a $:\n%s", view)
	}
}
