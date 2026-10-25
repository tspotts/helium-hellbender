# Picker on tview: replace bubbletea and lipgloss outright

The Picker is drawn by bubbletea v2 and lipgloss. After the Picker's own render work was optimised (#248–#251), #252 still measured 7% CPU animated against a 3% target. The profile put the cost below `Model.View`, in bubbletea's renderer (`flush` 36% of samples, `ansi.StringWidth` 14%) and its scheduler wake-ups, which `hh` cannot change. The Picker will now be drawn with tview (on tcell), keeping the prototype's look (`prototype/tview-picker`). The CPU gain is the expected reason and has not been measured: the prototype has no frame caching, so it cannot be compared with `main`, and the decision was taken without that comparison.

Decisions that are hard to reverse and surprising without context:

- **`picker.Model` and `search` stay as the state.** tview draws the Model and feeds it key events. Its `InputField` does not own the Query, so Delete word (Ctrl-W removes a whole Term) and the Completion box stay as they are.
- **The prototype's look is the target, not `main`'s.** Reverse-video Selection, a bordered Host list, and Source tiles titled `source · scope` in the Source's type colour. A Stale tile keeps `main`'s grey border and adds a STALE mark in its title. The Host list has no address column. `GLOSSARY.md` was reworded to match (Tile badge became Tile title).
- **Full parity, no dual stack.** Stacked, side-by-side and auto Layouts, all three Tile flows, every Highlight style, the Completion box, the Help box and the Footer are ported. The bubbletea Picker is replaced in one branch, with no flag selecting between renderers.
- **lipgloss is dropped too, not only bubbletea.** `highlight.go` and `sync_progress.go` use it for colour only, so both move to a colour path that does not need it. Leaving it would keep a second styling stack for two files.
- **Rendering is tested through tcell's `SimulationScreen`.** Goldens become a grid of cells instead of ANSI text, rebuilt for every Highlight style. The `picker.Model` and `search` tests do not change.

## Considered options

- **Fix the renderer cost on bubbletea (#258, #260, #261).** Superseded: each fix would be thrown away by the rewrite. #259's findings and #252's profile stay as the evidence for this ADR.
- **Port the prototype's look into lipgloss.** The agent that compared the two found the layout and plasma formula identical, so lipgloss could draw the look. It would not remove the renderer cost, which was the main reason to move.

## Consequences

About 20 to 25 render-bound test files, 114 golden files and the highlight gallery's demos have to be redone. New direct dependencies are `github.com/rivo/tview` and `github.com/gdamore/tcell/v2`; bubbletea, lipgloss and their Charm dependencies leave `go.mod`. The prototype was built and checked on a base 24 commits behind `main` (`make check`, `make cross` and `goreleaser check` passed there), so those checks have to be repeated on the real branch.
