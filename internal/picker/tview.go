package picker

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// The tview Picker. It is built beside the bubbletea one in terminal.go and is
// not reachable from hh yet. Model stays the state and receives the keys; this
// file only draws it and turns tcell events into Keys.

// staleGrey is the border of a tile with no Source or a Stale Scope.
var staleGrey = tcell.GetColor("#555555")

// runTview drives m on screen: it reads keys from it and returns when the user
// chooses a Host or cancels. A nil screen means the real terminal; tests pass a
// tcell SimulationScreen. blink is the Caret's blink period.
func runTview(m Model, screen tcell.Screen, blink time.Duration) (Action, error) {
	m.CaretOn = true
	p := newTviewPicker(m)
	if screen != nil {
		p.app.SetScreen(screen)
	}
	stop := make(chan struct{})
	defer close(stop)
	go p.blinkCaret(blink, stop)
	if err := p.app.Run(); err != nil {
		return Action{Kind: ActionCancel}, err
	}
	return p.act, nil
}

// tviewPicker is a Model drawn with tview. m and act are only touched on the
// application's event goroutine, from its input capture and queued updates.
type tviewPicker struct {
	m   Model
	act Action
	app *tview.Application

	query, count, tile *tview.TextView
	hosts              *tview.Table

	listedFor string // the Query the Host list rows were built for
	listed    bool
}

func newTviewPicker(m Model) *tviewPicker {
	p := &tviewPicker{
		m:     m,
		app:   tview.NewApplication(),
		query: tview.NewTextView().SetDynamicColors(true),
		count: tview.NewTextView().SetDynamicColors(true),
		tile:  tview.NewTextView().SetDynamicColors(true),
		hosts: tview.NewTable().SetSelectable(true, false),
	}
	p.hosts.SetSelectedStyle(tcell.StyleDefault.Reverse(true)).SetBorder(true).SetTitle(" hosts ")
	p.tile.SetBorder(true)
	body := tview.NewFlex().AddItem(p.hosts, 0, 2, false).AddItem(p.tile, 0, 3, false)
	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.query, 1, 0, false).
		AddItem(p.count, 1, 0, false).
		AddItem(body, 0, 1, false)
	p.app.SetRoot(root, true).SetFocus(p.query)
	p.app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		p.apply(keysFromEvent(ev))
		return nil
	})
	p.redraw()
	return p
}

// blinkCaret toggles the Caret every period until stop closes.
func (p *tviewPicker) blinkCaret(period time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(period)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			p.app.QueueUpdateDraw(func() {
				p.m.CaretOn = !p.m.CaretOn
				p.redraw()
			})
		}
	}
}

// apply feeds keys to the Model in order and stops the application on the first
// Action.
func (p *tviewPicker) apply(keys []Key) {
	p.m.CaretOn = true // a key press shows the caret
	for _, k := range keys {
		if k.Kind == KeyPageUp || k.Kind == KeyPageDown {
			_, _, _, k.Page = p.hosts.GetInnerRect()
		}
		var act Action
		p.m, act = p.m.Update(k)
		if act.Kind != ActionNone {
			p.act = act
			p.app.Stop()
			return
		}
	}
	p.redraw()
}

func (p *tviewPicker) redraw() {
	p.query.SetText(p.queryLine())
	p.count.SetText(fmt.Sprintf("[gray]  %d/%d", len(p.m.Matches), len(p.m.Matches)))
	p.listHosts()
	p.drawTile()
}

// queryLine is the prompt and the Query, with the Caret in reverse video over
// the character it is on, or over a blank at the end.
func (p *tviewPicker) queryLine() string {
	rs := []rune(p.m.Query)
	caret := min(max(p.m.Caret, 0), len(rs))
	under, after := " ", ""
	if caret < len(rs) {
		under, after = string(rs[caret]), string(rs[caret+1:])
	}
	const prompt = "[#C792EA::b]❯ [-:-:-]"
	if !p.m.CaretOn {
		return prompt + tview.Escape(string(rs[:caret])+under+after)
	}
	return prompt + tview.Escape(string(rs[:caret])) + "[::r]" + tview.Escape(under) + "[-:-:-]" + tview.Escape(after)
}

// listHosts rebuilds the Host list's rows when the Query changed, so the
// table keeps its scroll position while the Selection moves, then selects the
// Host the Model points at. This is not the per-frame memoisation the spec
// leaves out: without it every key press would reset the table's scroll.
func (p *tviewPicker) listHosts() {
	if !p.listed || p.listedFor != p.m.Query {
		p.hosts.Clear()
		for i, h := range p.m.Matches {
			p.hosts.SetCell(i, 0, tview.NewTableCell(tview.Escape(h.Name)).SetExpansion(1))
		}
		p.listed, p.listedFor = true, p.m.Query
	}
	p.hosts.Select(p.m.Cursor, 0)
}

// drawTile draws the Selection's first Source as a tile whose top border
// carries the Tile title: Source and Scope, tinted by the Source's type, and a
// STALE mark with a grey border when the Scope is Stale.
func (p *tviewPicker) drawTile() {
	h, _ := p.m.Selected()
	tiles := sourceTiles(h)
	if len(tiles) == 0 {
		p.tile.SetBorderColor(staleGrey).SetTitle("")
		p.tile.SetText("[gray]no sources")
		return
	}
	t := tiles[0]
	tint := tcell.GetColor(sourceColor(t.Type))
	title := fmt.Sprintf(" %s · %s ", tview.Escape(t.Source), tview.Escape(t.Scope))
	border := tint
	if t.Stale {
		title += "[#FF6B6B::b]STALE[-:-:-] "
		border = staleGrey
	}
	p.tile.SetBorderColor(border).SetTitle(title).SetTitleColor(tint)

	keyW := 0
	for _, r := range t.Rows {
		if !r.Boxed {
			keyW = max(keyW, utf8.RuneCountInString(r.Field))
		}
	}
	var b strings.Builder
	for _, r := range t.Rows {
		if r.Boxed {
			fmt.Fprintf(&b, "[gray]%s[-]\n", tview.Escape(r.Field))
			for _, kv := range r.Pairs {
				fmt.Fprintf(&b, "  [gray]%s[-]  %s\n", tview.Escape(kv[0]), tview.Escape(kv[1]))
			}
			continue
		}
		fmt.Fprintf(&b, "[gray]%s[-]%s  %s\n", tview.Escape(r.Field), strings.Repeat(" ", keyW-utf8.RuneCountInString(r.Field)), tview.Escape(r.Value))
	}
	p.tile.SetText(b.String())
}

// keysFromEvent maps a tcell key press to the Keys the Picker applies. A key
// the Picker does not use yields none.
func keysFromEvent(ev *tcell.EventKey) []Key {
	wordMove := ev.Modifiers()&(tcell.ModAlt|tcell.ModCtrl) != 0
	kind := func(k KeyKind) []Key { return []Key{{Kind: k}} }
	switch ev.Key() {
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModAlt != 0 {
			switch ev.Rune() {
			case 'b':
				return kind(KeyWordLeft)
			case 'f':
				return kind(KeyWordRight)
			}
			return nil
		}
		return []Key{{Kind: KeyRune, Rune: ev.Rune()}}
	case tcell.KeyLeft:
		if wordMove {
			return kind(KeyWordLeft)
		}
		return kind(KeyLeft)
	case tcell.KeyRight:
		if wordMove {
			return kind(KeyWordRight)
		}
		return kind(KeyRight)
	case tcell.KeyCtrlB:
		return kind(KeyLeft)
	case tcell.KeyCtrlF:
		return kind(KeyRight)
	case tcell.KeyHome, tcell.KeyCtrlA:
		return kind(KeyHome)
	case tcell.KeyEnd, tcell.KeyCtrlE:
		return kind(KeyEnd)
	case tcell.KeyDelete, tcell.KeyCtrlD:
		return kind(KeyDelete)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return kind(KeyBackspace)
	case tcell.KeyCtrlW:
		return kind(KeyDeleteWord)
	case tcell.KeyCtrlU:
		return kind(KeyDeleteToStart)
	case tcell.KeyCtrlK:
		return kind(KeyDeleteToEnd)
	case tcell.KeyUp, tcell.KeyCtrlP:
		return kind(KeyUp)
	case tcell.KeyDown, tcell.KeyCtrlN:
		return kind(KeyDown)
	case tcell.KeyPgUp:
		return kind(KeyPageUp)
	case tcell.KeyPgDn:
		return kind(KeyPageDown)
	case tcell.KeyTab:
		return kind(KeyTab)
	case tcell.KeyBacktab:
		return kind(KeyShiftTab)
	case tcell.KeyEnter:
		return kind(KeyEnter)
	case tcell.KeyF1:
		return kind(KeyHelp)
	case tcell.KeyEscape:
		return kind(KeyEsc)
	case tcell.KeyCtrlC:
		return kind(KeyCtrlC)
	}
	return nil
}
