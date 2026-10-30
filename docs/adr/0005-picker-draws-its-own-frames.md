# The Picker draws its own frames; bubbletea only reads keys

Status: Accepted; partly supersedes [ADR 0004](0004-picker-stays-on-bubbletea-tview-rejected.md) (its "No second renderer").

ADR 0004 kept the Picker on bubbletea, renderer included, and named the renderer's output as the next lever. #282 then measured the cheap levers on the real Cache copy (pty, 160x40, plasma, side-by-side, median of three 30 s runs): width work in `View` 5.4% to 4.9% (#293), `animatedFPS` 25 about 0.1 to 0.3 points (#295), GC tuning nothing measurable (#286). Animated stayed at about 4.5 to 4.8% against the 3% target, with `cursedRenderer.flush` (ultraviolet's parse of every frame into cells, then a diff) over half the profile.

A prototype (#296, branch `prototype/own-renderer-296`) that skipped the renderer and rewrote only changed rows reached 2.5% (`varB` 2.3%), but wrote about 3x the bytes and, in Ghostty, moved the cost: `hh` 5.2% to 2.3%, Ghostty 5.7% to 7.1%. #297 built it properly.

## Decision

`picker.Run` uses `tea.WithoutRenderer()`. bubbletea still reads keys and runs the Caret and Phase timers. The Picker draws its frames with `frameWriter` (`internal/picker/frame_writer.go`): a row is split into runs (the text between two SGR sequences), and only runs that differ from the previous frame are rewritten, with a cursor move, the run's SGR state, and `EL` when a row got shorter. A row with any other escape sequence is written whole. A frame is drawn when the Model changes, so `WithFPS`, `staticFPS` and `animatedFPS` are gone.

What this takes on, because `WithoutRenderer` skips it: raw mode and its restore, the alt screen, cursor hiding and bracketed paste, reading the terminal size and watching SIGWINCH (bubbletea reports 0x0 without a renderer, and `Run` ignores that), and colour downsampling (through `colorprofile`, a pass-through on true colour).

## Verified by

`x/vt` is a reference emulator, not a recording of a real terminal, and nothing but a manual run in Ghostty has exercised the synchronized update. `TestFrameWriterMatchesFullRepaint` replays the writer's output into an `x/vt` emulator, frame after frame (Phases, a changed Query, a resize, shrinking rows, wide runes, a hyperlink), and requires the same screen, styles included, as a full repaint of each frame. `TestFrameWriterSendsOnlyChangedRuns` pins that an unchanged frame writes nothing and one changed run writes about that run. The golden frames test `View`, which did not change.

## Consequences

- ADR 0004's "No second renderer" no longer holds; its tview rejection does. The decision there to keep bubbletea for input stays.
- Keyboard enhancement (kitty keyboard protocol) is no longer negotiated, since that was the renderer's job. The Picker's keys all arrive in legacy encoding; a key that needs the protocol would need it turned on in `Run`.
- Each frame is wrapped in a synchronized update (mode 2026) by `program.draw`. Without it the terminal redrew between the writes of one frame: in Ghostty the terminal's CPU rose from 8.6% to 10.2% when it was missing and fell to 6.6% with it. A terminal that does not know the mode ignores it, and `Run` resets it on exit.
- The measured figures are in #297; the look of the Highlight styles is unchanged.
