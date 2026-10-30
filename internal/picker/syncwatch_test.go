package picker

import (
	"errors"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// own is a Host whose only Source knows it as srcName.
func own(name, srcName string) model.Host {
	return model.Host{Name: name, Sources: []model.Provenance{{Source: "inv", Scope: "s", Name: srcName}}}
}

func listOf(hs ...model.Host) SearchFunc { return func(string) []model.Host { return hs } }

// footerLine is the drawn line that holds the Stale warning.
func footerLine(t *testing.T, m Model, width int) string {
	t.Helper()
	for _, l := range strings.Split(screen(m, width, 20), "\n") {
		if strings.Contains(l, "stale") {
			return strings.TrimRight(l, " ")
		}
	}
	t.Fatalf("no footer line in:\n%s", screen(m, width, 20))
	return ""
}

func TestFooterSaysSyncingOnTheStaleWarning(t *testing.T) {
	m := New(engine, "")
	m.Footer = "web1 is stale"
	if got := footerLine(t, m, 60); got != "web1 is stale" {
		t.Errorf("idle footer %q", got)
	}
	m.Syncing = true
	if got := footerLine(t, m, 60); got != "web1 is stale (syncing)" {
		t.Errorf("syncing footer %q", got)
	}
}

func TestSyncingAloneAddsNoFooter(t *testing.T) {
	m := New(engine, "")
	m.Syncing = true
	if strings.Contains(screen(m, 60, 20), "syncing") {
		t.Errorf("a Running Sync with nothing Stale to warn about drew a footer:\n%s", screen(m, 60, 20))
	}
}

func TestSyncingSuffixSurvivesAClippedWarning(t *testing.T) {
	m := New(engine, "")
	m.Footer = "web1 is stale: the last sync failed 3h ago, connection refused by the server"
	m.Syncing = true
	got := footerLine(t, m, 40)
	if !strings.HasSuffix(got, " (syncing)") || cells(got) > 40 {
		t.Errorf("clipped footer %q (%d cells)", got, cells(got))
	}
}

func TestReloadKeepsTheSelectionOnItsHost(t *testing.T) {
	m := New(listOf(own("web1", "web1"), own("app2", "app2"), own("db1", "db1")), "")
	m.Cursor = 2
	m.Reload(Reloaded{Search: listOf(own("db1", "db1"), own("web1", "web1"), own("zed9", "zed9"))})
	if got := m.Matches[m.Cursor].Name; got != "db1" {
		t.Errorf("Selection moved to %q", got)
	}
}

func TestReloadFindsARenamedHostByWhatItsSourceCallsIt(t *testing.T) {
	m := New(listOf(own("web1", "web1"), own("db1", "db1")), "")
	m.Cursor = 1
	m.Reload(Reloaded{Search: listOf(own("db1.example.com", "db1"), own("web1", "web1"), own("aaa", "aaa"))})
	if got := m.Matches[m.Cursor].Name; got != "db1.example.com" {
		t.Errorf("Selection moved to %q", got)
	}
}

func TestReloadClampsTheSelectionWhenItsHostIsGone(t *testing.T) {
	m := New(listOf(own("web1", "web1"), own("app2", "app2"), own("db1", "db1")), "")
	m.Cursor = 2
	m.Reload(Reloaded{Search: listOf(own("x1", "x1"), own("x2", "x2"))})
	if m.Cursor != 1 {
		t.Errorf("Cursor %d, want the last row", m.Cursor)
	}
	m.Reload(Reloaded{Search: listOf()})
	if m.Cursor != 0 || len(m.Matches) != 0 {
		t.Errorf("Cursor %d over %d matches", m.Cursor, len(m.Matches))
	}
}

func TestReloadLeavesTheQueryAndOpenBoxesAlone(t *testing.T) {
	m := New(engine, "web")
	m.Caret = 2
	m.HelpOpen = true
	m.Reload(Reloaded{Search: engine, Footer: "fresh"})
	if m.Query != "web" || m.Caret != 2 || !m.HelpOpen {
		t.Errorf("Query %q Caret %d HelpOpen %v", m.Query, m.Caret, m.HelpOpen)
	}
	if m.Footer != "fresh" {
		t.Errorf("Footer %q", m.Footer)
	}
}

// watched is a program whose Sync is a held flag and a count of Reloads.
type watched struct {
	p       *program
	held    bool
	reloads int
	fail    bool
}

func newWatched(spawned <-chan struct{}) *watched {
	w := &watched{}
	w.p = &program{m: New(engine, ""), w: 80, h: 20}
	w.p.m.Footer = "stale"
	w.p.m.Sync = &SyncWatch{
		Probe:   func() bool { return w.held },
		Spawned: spawned,
		Reload: func() (Reloaded, error) {
			w.reloads++
			if w.fail {
				return Reloaded{}, errors.New("cache busy")
			}
			return Reloaded{Search: engine, Footer: "fresh"}, nil
		},
	}
	w.p.startSync()
	return w
}

func (w *watched) tick() { w.p.update(syncMsg{}) }

func TestARunningSyncShowsUntilItEndsThenReloads(t *testing.T) {
	w := newWatched(nil)
	if w.p.m.Syncing {
		t.Fatal("nothing is running")
	}
	w.held = true
	w.tick()
	if !w.p.m.Syncing || w.reloads != 0 {
		t.Fatalf("Syncing %v, reloads %d", w.p.m.Syncing, w.reloads)
	}
	w.tick()
	if w.reloads != 0 {
		t.Errorf("reloaded while the Sync was still running")
	}
	w.held = false
	w.tick()
	if w.p.m.Syncing || w.reloads != 1 || w.p.m.Footer != "fresh" {
		t.Errorf("Syncing %v, reloads %d, Footer %q", w.p.m.Syncing, w.reloads, w.p.m.Footer)
	}
	w.tick()
	if w.reloads != 1 {
		t.Errorf("an idle tick reloaded again")
	}
}

func TestASyncAlreadyRunningWhenThePickerOpensShowsAtOnce(t *testing.T) {
	w := newWatched(nil)
	w.held = true
	w.p.startSync()
	if !w.p.m.Syncing {
		t.Error("the first frame should already say syncing")
	}
	w.held = false
	w.tick()
	if w.p.m.Syncing || w.reloads != 1 {
		t.Errorf("Syncing %v, reloads %d", w.p.m.Syncing, w.reloads)
	}
}

func TestASpawnedSyncShowsBeforeItTakesTheLock(t *testing.T) {
	exit := make(chan struct{})
	w := newWatched(exit)
	if !w.p.m.Syncing {
		t.Fatal("the Sync this run spawned should show from the first frame")
	}
	w.tick()
	if !w.p.m.Syncing || w.reloads != 0 {
		t.Errorf("Syncing %v, reloads %d while the child has not taken the lock", w.p.m.Syncing, w.reloads)
	}
	w.held = true
	w.tick()
	w.held = false
	close(exit)
	w.tick()
	if w.p.m.Syncing || w.reloads != 1 {
		t.Errorf("Syncing %v, reloads %d", w.p.m.Syncing, w.reloads)
	}
	w.tick()
	if w.reloads != 1 {
		t.Errorf("the exited child reloaded again")
	}
}

func TestASpawnedSyncThatExitsWithoutTheLockEndsTheIndicator(t *testing.T) {
	exit := make(chan struct{})
	w := newWatched(exit)
	close(exit)
	w.tick()
	if w.p.m.Syncing {
		t.Error("the child is gone and never held the lock, but the Picker still says syncing")
	}
	if w.reloads != 1 {
		t.Errorf("reloads %d: a child that finished between ticks has changed the Cache", w.reloads)
	}
}

func TestAnExitedChildDoesNotEndASyncThatStillHoldsTheLock(t *testing.T) {
	exit := make(chan struct{})
	w := newWatched(exit)
	w.held = true
	close(exit)
	w.tick()
	if !w.p.m.Syncing || w.reloads != 0 {
		t.Errorf("Syncing %v, reloads %d: another Sync still holds the lock", w.p.m.Syncing, w.reloads)
	}
}

func TestAFailedReloadKeepsWhatThePickerHad(t *testing.T) {
	w := newWatched(nil)
	w.held = true
	w.tick()
	w.held, w.fail = false, true
	w.tick()
	if w.p.m.Syncing || w.p.m.Footer != "stale" {
		t.Errorf("Syncing %v, Footer %q", w.p.m.Syncing, w.p.m.Footer)
	}
}

func TestOnlyAPickerWithASyncWatchKeepsTicking(t *testing.T) {
	w := newWatched(nil)
	if _, cmd := w.p.update(syncMsg{}); cmd == nil {
		t.Error("a watched Picker should schedule its next look")
	}
	p := &program{m: New(engine, ""), w: 80, h: 20}
	p.startSync()
	if _, cmd := p.update(syncMsg{}); cmd != nil {
		t.Error("a Picker with no SyncWatch should not tick")
	}
}
