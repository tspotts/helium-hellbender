# Five Highlights play Terminal Text Effects through tuiffects, behind a cache

Status: Accepted

A prototype (branch `prototype/highlight-fx-libs`) tried third-party libraries for fancier Highlight styles. Of the effects tried, seven were kept: `radar` and `crt`, which are plain functions of the cell and the Phase, and five from Terminal Text Effects (`decrypt`, `vhstape`, `unstable`, `sweep`, `matrix`), which are not. The prototype also tried a Tetris effect (cells, then real tetrominoes with a stacking AI); it did not read as Tetris at one line of text and was dropped. It stays in the branch's history (289d66e).

A Terminal Text Effect is a simulation: characters move along paths, scenes change their symbols and colours, and an effect plays once. Every other Highlight is a function of the style, the run, its offset and the Phase, which is why `Model` stays a value and the layout caches can key on the Phase. Making the Model carry simulations would have undone that.

## Decision

The five effects come from `github.com/Gaurav-Gosain/tuiffects`, a Go port of Terminal Text Effects. `renderHighlight` keeps its signature. Behind it, `internal/picker/tte.go` keeps one simulation per (style, row salt, run text) in a mutex-guarded cache:

- A run is drawn at a Phase by advancing its simulation to that Phase, five tuiffects frames per Phase (the effects are written for 60fps; a Phase is 80ms). A second draw at the same Phase returns the frame already drawn, so drawing a run many times in a frame costs one step.
- A Phase that went backwards, or a gap of more than 64 Phases, starts the simulation again from the same seed, so the first frame of a run is always the same.
- A finished effect shows its settled text for 10 Phases, then plays again on a new seed.
- The cache holds 1024 simulations and is emptied when full, as `boldFg` does at 4096.
- A run with any character that is not one byte is drawn in the plain highlight. The canvas is a column per byte.
- Each effect is three rows high and its rows are laid onto the run's one line. Each settles in its own palette, so no two read as the same blend; `decrypt` keeps the house sunset.

`matrix` keeps its name, so a config with `picker_highlight = "matrix"` now plays the new effect in place of the old flicker. The old effect is not kept.

## Consequences

- The binary grows from 15,212,434 to 16,009,026 bytes (+5.2%, `-trimpath -s -w`, darwin/arm64), for the library's 35 effects of which five are used.
- `renderHighlight` has no row, so rows that match the same text ("web" in every row) first shared one simulation and showed the same glyphs. The key and the seed now also carry a hash of the row's whole text (`drawRuns` computes it), so each row plays its own. Two rows with identical text still play alike, and every row costs a cache entry, hence the cache holds 1024.
- Playing times: `vhstape` about 11s, `unstable` and `sweep` about 3.6s, `matrix` about 2s (four frames a Phase instead of five, which was 1.6s and too fast), each followed by 0.8s of rest. They are the prototype's speeds, which were judged in a terminal there; nothing here has been watched at the Picker's real tick.
- `decrypt` was changed from the prototype's speed after it was used: it took 6 to 11s to reveal the match, which is too slow to be of use, and rested 0.8s, too short to read it. It now plays 13 frames a Phase instead of 5, about 4s, and rests 2s. The other four are untouched.
- A style that is not drawn for a while (a Query that no longer matches) leaves its simulation in the cache until it is emptied.
- tuiffects is a young library (v0.7.1). Its API is used through `Engine`, `Effect` and the per-effect `Default…Config`, so a new version is one place to fix.

## Amendment: `binarypath`

A sixth effect, `binarypath`, joins the five (branch `prototype/binarypath-highlight` holds the prototype that chose its tuning). Upstream builds `max(1, 0.08 * characters)` groups at once, which on a run of a few characters is one, so the characters rebuild one after another. It runs one group per character (`ActiveBinaryGroups = 1`) at half upstream's movement speed, so every character is built together. It plays in about 1.5s and rests 0.8s, and settles in red, pink and pale with red 0s and 1s while it builds. It uses the default five frames a Phase and the default rest. Like `matrix` and `decrypt`, its digits are replaced characters, so the width never changes.
