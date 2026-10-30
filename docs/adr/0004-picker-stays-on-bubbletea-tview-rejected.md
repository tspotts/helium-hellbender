# The Picker stays on bubbletea: a tview rewrite was tried and abandoned

Status: Accepted; partly superseded by [ADR 0005](0005-picker-draws-its-own-frames.md). The Picker later drew its own frames instead of using bubbletea's renderer. The tview rejection stands.

After the Picker's own render work (#248–#251, #255–#257), #252 still measured 7% CPU animated against a 3% target. The profile put the cost in bubbletea's renderer, not in `Model.View`. On 2026-10-25 the Picker was rewritten on tview (on tcell) in the hope of a lower figure: Tile flows, Highlight styles, the Completion box, the Help box and the Layouts were ported, and `hh` was switched over. The rewrite was then abandoned and reverted. The Picker is drawn by bubbletea v2 and lipgloss, as at #257.

What was measured (pty, 600 Hosts, 160x40, plasma Highlight, side-by-side Layout, Query `dbpaymentsshard`, `hh` built with `-tags hhprofile`):

| | bubbletea at #257 | tview, as cut over | tview after tuning |
|---|---|---|---|
| plasma, animated | 7% | 18% | about 7% |
| underline, idle | 1% | 2.3% | 1.0% |

The first tview figure was far worse than expected. The Host list was rebuilt three times a frame and every row went through ANSI text, tview colour tags and tview's grapheme segmentation. Building each row once, painting the Host list straight into cells, caching the Host detail's cells between frames and replacing Pages and Flex with a plain layout got it back to about parity. None of that reached the 3% target, and what was left was inside tcell (`Show`, `SetContent`) and in building Highlight runs, which a rewrite of `highlight.go` would have been needed to remove.

Decisions that are hard to reverse and surprising without context:

- **No second renderer.** The CPU gain was the only reason to move, and it was not there: parity after the tuning work, with the cost of owning a rewrite of about 20 test files, 114 goldens and the demos. The bubbletea Picker stays.
- **The tuning that was found is not carried over.** The Host-list and Host-detail caching worked on tview's text pipeline. #256 and #257 already cache the equivalent work on the bubbletea side.
- **The next lever is the renderer's own output, not the toolkit.** If the 7% needs lowering, the open questions are how much of each frame bubbletea rewrites and how often an Animated Highlight needs a frame, not which TUI library draws it.

## Considered options

- **Tune tview to the 3% target.** Stopped at about 7%: the remaining cost was tcell's diff and write path and the ANSI-to-cells step for Highlights.
- **Fix the renderer cost on bubbletea (#258, #260, #261).** Closed as superseded when the tview rewrite was decided, so nothing from it was built. It is the route to lower the 7% from here; #259's findings and #252's profile are its evidence.

## Consequences

The tview work (#262, #277–#280) is reverted on `main`; `go.mod` has no tview or tcell. GLOSSARY.md is as it was at #257 (Tile badge, not Tile title). The tview issues #254 and #263–#276 are closed as not planned.
