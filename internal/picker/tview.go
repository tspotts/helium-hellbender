package picker

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/tspotts/helium-hellbender/internal/search"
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
	return runTviewAnimated(m, screen, blink, shimmerEvery)
}

// runTviewAnimated is runTview with the period an Animated Highlight advances
// at.
func runTviewAnimated(m Model, screen tcell.Screen, blink, shimmer time.Duration) (Action, error) {
	m.CaretOn = true
	p := newTviewPicker(m)
	if screen != nil {
		p.app.SetScreen(screen)
	}
	stop := make(chan struct{})
	defer close(stop)
	go p.blinkCaret(blink, stop)
	if Animated(m.Options.Highlight) {
		go p.shimmer(shimmer, stop)
	}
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

	query, box, count, footer, hints *tview.TextView
	detail                           *detailPane
	hosts                            *hostList
	root, body                       *tview.Flex
	pages                            *tview.Pages

	rows *hostRows
}

func newTviewPicker(m Model) *tviewPicker {
	p := &tviewPicker{
		m:      m,
		app:    tview.NewApplication(),
		query:  tview.NewTextView().SetDynamicColors(true),
		box:    tview.NewTextView().SetDynamicColors(true).SetWrap(false),
		count:  tview.NewTextView().SetDynamicColors(true).SetWrap(false), // a long previewed Term is cut, not wrapped out of sight
		footer: tview.NewTextView().SetDynamicColors(true),
		hints:  tview.NewTextView().SetDynamicColors(true),
		detail: newDetailPane(),
		hosts:  &hostList{Table: tview.NewTable().SetSelectable(true, false)},
		rows:   &hostRows{room: math.MaxInt32},
	}
	p.hosts.rows = p.rows
	p.hosts.SetContent(p.rows)
	p.hosts.SetSelectedStyle(tcell.StyleDefault.Reverse(true)).SetBorder(true).SetTitle(" hosts ")
	p.body = tview.NewFlex().AddItem(p.hosts, 0, 2, false).AddItem(p.detail, 0, 3, false)
	p.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.query, 1, 0, false).
		AddItem(p.box, 0, 0, false).
		AddItem(p.count, 1, 0, false).
		AddItem(p.body, 0, 1, false).
		AddItem(p.footer, 0, 0, false).
		AddItem(p.hints, 1, 0, false)
	p.pages = tview.NewPages().AddPage("picker", p.root, true, true).AddPage("help", newHelpBox(), true, false)
	// The Query line is laid out for the width it is drawn at, which is only
	// known then: the hint beside the Query is left out when it does not fit.
	p.query.SetDrawFunc(func(_ tcell.Screen, x, y, w, h int) (int, int, int, int) {
		p.query.SetText(p.queryLine(w))
		return x, y, w, h
	})
	// The Layout is chosen for the size the body is drawn at, so auto follows
	// the window as it resizes.
	p.body.SetDrawFunc(func(_ tcell.Screen, x, y, w, h int) (int, int, int, int) {
		p.arrange(w, h)
		return x, y, w, h
	})
	// The Completion box is sized for the screen it is drawn on: it is one line
	// or left out when the screen is short.
	p.root.SetDrawFunc(func(_ tcell.Screen, x, y, w, h int) (int, int, int, int) {
		lines := p.m.completionText(w, h)
		p.box.SetText(strings.Join(lines, "\n"))
		p.root.ResizeItem(p.box, len(lines), 0)
		return x, y, w, h
	})
	p.app.SetRoot(p.pages, true).SetFocus(p.query)
	p.app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		p.apply(keysFromEvent(ev))
		return nil
	})
	p.redraw()
	return p
}

// hostList is the Host list's table. tview restyles the whole Selection row,
// which would drop the Highlight's marks from it, so Draw puts the row's text
// back over the reverse video with its marks.
type hostList struct {
	*tview.Table
	rows *hostRows
}

func (l *hostList) Draw(screen tcell.Screen) {
	x, y, w, h := l.GetInnerRect()
	l.rows.room = w
	l.Table.Draw(screen)
	row, _ := l.GetSelection()
	offset, _ := l.GetOffset()
	if cell := l.GetCell(row, 0); cell != nil && row >= offset && row-offset < h {
		tview.Print(screen, "[::r]"+cell.Text, x, y+row-offset, w, tview.AlignLeft, tcell.ColorDefault)
	}
}

// arrange sets the body's Layout for w by h cells: side by side gives the Host
// list the full height with the Host detail in a pane to its right; stacked
// puts the Host detail under the Host list. In stacked the Host list keeps its
// preferred rows (at least the Selection) and the Host detail gets what it
// needs of the rest, and the Host list gets what the Host detail does not use.
func (p *tviewPicker) arrange(w, h int) {
	if p.m.sideBySideAt(w) {
		p.body.SetDirection(tview.FlexColumn)
		p.body.ResizeItem(p.hosts, 0, 2).ResizeItem(p.detail, 0, 3)
		p.detail.budget = 0
		return
	}
	p.body.SetDirection(tview.FlexRow)
	need := 1                                         // the "no sources" line
	listMin := min(len(p.m.Matches), listMinRows) + 2 // rows and border
	if len(p.detail.tiles) > 0 {
		need = flowTiles(p.detail.tiles, w, h-listMin, p.m.Options.TileFlow).rows
	}
	detailH := max(min(need, h-listMin), 0)
	p.detail.budget = max(h-listMin, 0)
	p.body.ResizeItem(p.hosts, h-detailH, 0).ResizeItem(p.detail, detailH, 0)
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

// shimmer advances an Animated Highlight one Phase every period until stop
// closes. A static style has no such timer.
func (p *tviewPicker) shimmer(period time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(period)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			p.app.QueueUpdateDraw(func() {
				p.m.Phase++
				p.setHighlight()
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
	p.count.SetText("[gray]" + tview.Escape(fmt.Sprintf("  %d/%d", len(p.m.Matches), len(p.m.Matches))+p.m.previewNote()))
	p.listHosts()
	p.hints.SetText("[gray]" + tview.Escape(p.m.keyHints()))
	p.footer.SetText(tview.Escape(p.m.Footer))
	footerRows := 0
	if p.m.Footer != "" {
		footerRows = 1
	}
	p.root.ResizeItem(p.footer, footerRows, 0)
	if p.m.HelpOpen {
		p.pages.ShowPage("help")
	} else {
		p.pages.HidePage("help")
	}
	h, _ := p.m.Selected()
	p.detail.tiles = sourceTiles(h)
	p.detail.flow = p.m.Options.TileFlow
	p.setHighlight()
}

// setHighlight points the Host list and the Host detail at the Query, style and
// Phase they mark matches with.
func (p *tviewPicker) setHighlight() {
	q := search.Parse(p.m.shownQuery())
	p.rows.q, p.rows.hs, p.rows.phase = q, p.m.Options.Highlight, p.m.Phase
	p.detail.hl = highlighter(q, p.m.Options.Highlight, p.m.Phase)
}

// queryLine is the prompt and the Query, with the Caret in reverse video over
// the character it is on, or over a blank at the end, then the hint when it
// fits beside a Query of at least queryMinRoom cells in width cells.
func (p *tviewPicker) queryLine(width int) string {
	rs := []rune(p.m.Query)
	caret := min(max(p.m.Caret, 0), len(rs))
	under, after := " ", ""
	if caret < len(rs) {
		under, after = string(rs[caret]), string(rs[caret+1:])
	}
	const prompt = "[#C792EA::b]❯ [-:-:-]"
	line := prompt + tview.Escape(string(rs[:caret])+under+after)
	if p.m.CaretOn {
		line = prompt + tview.Escape(string(rs[:caret])) + "[::r]" + tview.Escape(under) + "[-:-:-]" + tview.Escape(after)
	}
	if hw := ansi.StringWidth(p.m.hint); hw > 0 && width-2-hintGap-hw >= queryMinRoom {
		line += strings.Repeat(" ", hintGap) + "[gray]" + tview.Escape(p.m.hint)
	}
	return line
}

// listHosts points the Host list at the Hosts the Model matched, then selects
// the Host the Model points at. The table keeps its scroll position while the
// Selection moves.
func (p *tviewPicker) listHosts() {
	p.rows.hosts = p.m.Matches
	p.hosts.Select(p.m.Cursor, 0)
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
