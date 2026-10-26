package picker

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// tviewSession is runTview on a SimulationScreen: keys go in through the
// screen and the cell grid comes back out, so a test asserts what is on screen
// and never which tview widget drew it.
type tviewSession struct {
	t    *testing.T
	sim  *readySim
	done chan tviewResult
}

// readySim makes a SimulationScreen safe to read while the application draws
// on it. tcell's Init writes the screen's fields without a lock, so ready
// closes once it is done; GetContents hands out the live cells, so Show and
// snapshot take drawing.
type readySim struct {
	tcell.SimulationScreen
	ready   chan struct{}
	drawing sync.Mutex
	shows   atomic.Int64 // frames drawn, for tests of what redraws on a timer
	w, h    int          // the size the screen is set to as it starts, so no frame is drawn at the default
}

func (r *readySim) Show() {
	r.drawing.Lock()
	defer r.drawing.Unlock()
	r.shows.Add(1)
	r.SimulationScreen.Show()
}

// snapshot is a copy of the cell grid at a moment between two frames.
func (r *readySim) snapshot() ([]tcell.SimCell, int, int) {
	r.drawing.Lock()
	defer r.drawing.Unlock()
	cs, w, h := r.GetContents()
	return append([]tcell.SimCell(nil), cs...), w, h
}

func (r *readySim) Init() error {
	err := r.SimulationScreen.Init()
	r.SimulationScreen.SetSize(r.w, r.h)
	close(r.ready)
	return err
}

type tviewResult struct {
	act Action
	err error
}

// startTview runs m on a w x h screen and returns once the first frame is up
// at that size. The Caret does not blink during a test, so frames are stable.
func startTview(t *testing.T, m Model, w, h int) *tviewSession {
	t.Helper()
	return startTviewBlinking(t, m, w, h, time.Hour)
}

// startTviewBlinking is startTview with the Caret blinking every blink.
func startTviewBlinking(t *testing.T, m Model, w, h int, blink time.Duration) *tviewSession {
	t.Helper()
	return startTviewSized(t, m, w, h, blink, "hosts")
}

// startTviewAnySize is startTview for sizes too small to show the Host list's
// title: it waits for the first frame at that size and nothing more.
func startTviewAnySize(t *testing.T, m Model, w, h int) *tviewSession {
	t.Helper()
	return startTviewSized(t, m, w, h, time.Hour, "")
}

// startTviewSized waits for a first frame at w x h that contains marker.
func startTviewSized(t *testing.T, m Model, w, h int, blink time.Duration, marker string) *tviewSession {
	t.Helper()
	return startTviewWith(t, m, w, h, blink, shimmerEvery, marker)
}

// startTviewAnimated is startTview with an Animated Highlight advancing every
// shimmer; a test that wants a fixed Phase passes a period it never reaches.
func startTviewAnimated(t *testing.T, m Model, w, h int, shimmer time.Duration) *tviewSession {
	t.Helper()
	return startTviewWith(t, m, w, h, time.Hour, shimmer, "hosts")
}

func startTviewWith(t *testing.T, m Model, w, h int, blink, shimmer time.Duration, marker string) *tviewSession {
	t.Helper()
	sim := &readySim{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), ready: make(chan struct{}), w: w, h: h}
	s := &tviewSession{t: t, sim: sim, done: make(chan tviewResult, 1)}
	go func() {
		act, err := runTviewAnimated(m, sim, blink, shimmer)
		s.done <- tviewResult{act, err}
	}()
	t.Cleanup(sim.Fini)
	<-sim.ready
	s.waitFor(fmt.Sprintf("a %dx%d frame", w, h), func(screen string) bool {
		_, cw, ch := sim.snapshot()
		return cw == w && ch == h && strings.Contains(screen, marker)
	})
	return s
}

// screen is the rune grid, one line per row, trailing blanks trimmed.
func (s *tviewSession) screen() string {
	cs, w, h := s.sim.snapshot()
	lines := make([]string, h)
	for y := range lines {
		var b strings.Builder
		for x := 0; x < w; x++ {
			c := cs[y*w+x]
			if len(c.Runes) == 0 || c.Runes[0] == 0 {
				b.WriteRune(' ')
				continue
			}
			b.WriteRune(c.Runes[0])
			if ansi.StringWidth(string(c.Runes)) == 2 {
				// The simulation keeps what an earlier frame drew in the cell a
				// wide character covers; a terminal shows nothing there.
				b.WriteRune(' ')
				x++
			}
		}
		lines[y] = strings.TrimRight(b.String(), " ")
	}
	return strings.Join(lines, "\n")
}

// attrsOf is the text attributes of a cell's style. tcell keeps underline in
// its own field, which is what a terminal is told to draw, so it counts as the
// attribute even where tview has cleared the mask bit.
func attrsOf(st tcell.Style) tcell.AttrMask {
	_, _, attrs := st.Decompose()
	if st.GetUnderlineStyle() != tcell.UnderlineStyleNone {
		attrs |= tcell.AttrUnderline
	}
	return attrs
}

// styled lists the runs of cells with a text attribute set (reverse, bold, underline),
// so a golden shows the Selection without dumping every colour.
func (s *tviewSession) styled() string {
	cs, w, h := s.sim.snapshot()
	var out strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; {
			attrs := attrsOf(cs[y*w+x].Style)
			if attrs&(tcell.AttrReverse|tcell.AttrBold|tcell.AttrUnderline) == 0 {
				x++
				continue
			}
			end := x
			for end < w {
				a := attrsOf(cs[y*w+end].Style)
				if a != attrs {
					break
				}
				end++
			}
			fmt.Fprintf(&out, "row %d cols %d-%d:", y, x, end-1)
			for _, n := range []struct {
				flag tcell.AttrMask
				name string
			}{{tcell.AttrReverse, "reverse"}, {tcell.AttrBold, "bold"}, {tcell.AttrUnderline, "underline"}} {
				if attrs&n.flag != 0 {
					out.WriteString(" " + n.name)
				}
			}
			out.WriteString("\n")
			x = end
		}
	}
	return out.String()
}

// waitFor polls the screen until pred holds, then returns the screen.
func (s *tviewSession) waitFor(what string, pred func(screen string) bool) string {
	s.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if screen := s.screen(); pred(screen) {
			return screen
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting for %s; screen:\n%s", what, s.screen())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (s *tviewSession) key(k tcell.Key, mod tcell.ModMask) { s.sim.InjectKey(k, 0, mod) }

func (s *tviewSession) typeText(text string) {
	for _, r := range text {
		s.sim.InjectKey(tcell.KeyRune, r, 0)
	}
}

// result waits for Run to return.
func (s *tviewSession) result() (Action, error) {
	s.t.Helper()
	select {
	case r := <-s.done:
		return r.act, r.err
	case <-time.After(5 * time.Second):
		s.t.Fatalf("Run did not return; screen:\n%s", s.screen())
	}
	return Action{}, nil
}

func tviewHosts() []model.Host {
	host := func(name, ip string, sources ...model.Provenance) model.Host {
		return model.Host{Name: name, Addresses: []model.Address{{Kind: model.KindInternal, Value: ip}}, Sources: sources}
	}
	gcp := func(scope string) model.Provenance {
		return model.Provenance{Source: "gcp-prod", SourceType: "gcp", Scope: scope,
			Addresses:  []model.Address{{Kind: model.KindInternal, Value: "10.0.0.1"}},
			Attributes: map[string]model.Values{"zone": {"us-central1-a"}}}
	}
	chef := func(scope string, stale bool) model.Provenance {
		return model.Provenance{Source: "chef", SourceType: "chef", Scope: scope, Stale: stale,
			Attributes: map[string]model.Values{"environment": {"production"}}}
	}
	return []model.Host{
		host("web-01.example.com", "10.0.0.1", gcp("proj-web")),
		host("web-02.example.com", "10.0.0.2", chef("prod", true)),
		host("db-01.example.com", "10.0.1.1", gcp("proj-db")),
	}
}

func tviewModel(query string) Model {
	hosts := tviewHosts()
	m := New(func(q string) []model.Host { return search.Run(hosts, search.Parse(q)) }, query)
	m.Options.Layout = settings.LayoutSideBySide // the Layout these tests were written against
	return m
}

func TestTviewDrawsQueryLineMatchCountHostListAndSourceTile(t *testing.T) {
	s := startTview(t, tviewModel(""), 100, 14)
	screen := s.screen()
	for _, want := range []string{"❯", "3/3", "hosts", "db-01.example.com", "web-01.example.com", "web-02.example.com", "gcp-prod · proj-db", "zone", "us-central1-a"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
}

func TestTviewTypingRerunsTheSearch(t *testing.T) {
	s := startTview(t, tviewModel(""), 100, 14)
	s.typeText("db")
	screen := s.waitFor("the Search to narrow", func(screen string) bool { return strings.Contains(screen, "1/1") })
	if !strings.Contains(screen, "❯ db") || !strings.Contains(screen, "db-01.example.com") || strings.Contains(screen, "web-01") {
		t.Errorf("Host list not narrowed to db:\n%s", screen)
	}
	if !strings.Contains(screen, "gcp-prod · proj-db") {
		t.Errorf("tile did not follow the only match:\n%s", screen)
	}
}

func TestTviewSelectingAHostUpdatesTheTileAndEnterChoosesIt(t *testing.T) {
	s := startTview(t, tviewModel(""), 100, 14)
	s.key(tcell.KeyDown, 0)
	s.waitFor("the first move", func(screen string) bool { return strings.Contains(screen, "gcp-prod · proj-web") })
	s.key(tcell.KeyDown, 0)
	screen := s.waitFor("the second move", func(screen string) bool { return strings.Contains(screen, "chef · prod") })
	if !strings.Contains(screen, "STALE") || strings.Contains(screen, "gcp-prod · proj-web") {
		t.Errorf("tile must show the second Host's stale chef Scope:\n%s", screen)
	}
	s.key(tcell.KeyEnter, 0)
	act, err := s.result()
	if err != nil {
		t.Fatal(err)
	}
	if act.Kind != ActionChoose || act.Host.Name != "web-02.example.com" {
		t.Errorf("action = %+v, want to choose web-02.example.com", act)
	}
}

func TestTviewEscCancels(t *testing.T) {
	s := startTview(t, tviewModel(""), 100, 14)
	s.key(tcell.KeyEsc, 0)
	if act, err := s.result(); err != nil || act.Kind != ActionCancel {
		t.Errorf("got %+v, %v; want cancel", act, err)
	}
}

func TestTviewQueryLineEditsAsModelDefines(t *testing.T) {
	s := startTview(t, tviewModel("web role:db"), 100, 14)
	s.waitFor("the starting Query", func(screen string) bool { return strings.Contains(screen, "❯ web role:db") })

	// Delete word removes the whole Term before the Caret.
	s.key(tcell.KeyCtrlW, tcell.ModCtrl)
	s.waitFor("Delete word", func(screen string) bool {
		return strings.Contains(screen, "❯ web") && !strings.Contains(screen, "role:db")
	})

	// A word move puts the Caret at the start of the word, so typing lands there.
	s.sim.InjectKey(tcell.KeyRune, 'b', tcell.ModAlt)
	s.typeText("x")
	s.waitFor("an insert at the word start", func(screen string) bool { return strings.Contains(screen, "❯ xweb") })

	// Alt-f and Ctrl-Right move a word forward.
	s.key(tcell.KeyHome, 0)
	s.sim.InjectKey(tcell.KeyRune, 'f', tcell.ModAlt)
	s.typeText("1")
	s.waitFor("Alt-f", func(screen string) bool { return strings.Contains(screen, "❯ xweb1") })
	s.key(tcell.KeyHome, 0)
	s.key(tcell.KeyRight, tcell.ModCtrl)
	s.typeText("2")
	s.waitFor("Ctrl-Right", func(screen string) bool { return strings.Contains(screen, "❯ xweb12") })

	s.key(tcell.KeyHome, 0)
	s.key(tcell.KeyDelete, 0)
	s.waitFor("Delete at Home", func(screen string) bool {
		return strings.Contains(screen, "❯ web12") && !strings.Contains(screen, "xweb")
	})
}

func TestTviewEnterChoosesTheHostASearchLeftSelected(t *testing.T) {
	s := startTview(t, tviewModel("web"), 100, 14)
	s.typeText("-02")
	s.waitFor("the Search to narrow", func(screen string) bool { return strings.Contains(screen, "2/2") })
	s.key(tcell.KeyEnter, 0)
	if act, err := s.result(); err != nil || act.Kind != ActionChoose || act.Host.Name != "web-02.example.com" {
		t.Errorf("got %+v, %v; want to choose web-02.example.com", act, err)
	}
}

func TestTviewGoldenFrame(t *testing.T) {
	s := startTview(t, tviewModel(""), 100, 14)
	s.key(tcell.KeyDown, 0)
	s.key(tcell.KeyDown, 0)
	s.waitFor("the Selection to move", func(screen string) bool { return strings.Contains(screen, "chef · prod") })
	got := "# Golden frame of the tview Picker, generated from our own screen, not a recording of an external tool.\n" +
		"# Rune grid, then the runs of cells with reverse or bold set. Regenerate: go test ./internal/picker -run Golden -update\n" +
		"== rune grid 100x14 ==\n" + s.screen() + "\n== reverse and bold runs ==\n" + s.styled()
	checkGolden(t, "tview-tracer.txt", got)
}
