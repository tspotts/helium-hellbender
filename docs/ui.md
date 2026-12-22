# Picker UI reference

Labels use the terms in [GLOSSARY.md](../GLOSSARY.md#picker-ui). Layout comes from `internal/picker/view.go`.

## Layouts

The `picker_layout` setting picks the Layout. Besides the `--picker-layout` flag there is no toggle key.

| `picker_layout` | Layout |
| --- | --- |
| `"stacked"` (default) | Stacked layout: the Host detail below the Host list, as drawn below. |
| `"side-by-side"` | Side-by-side layout at any width. In a narrow terminal the panes are cramped and tiles are clipped. |
| `"auto"` | Side-by-side layout when the terminal is at least 100 columns wide; Stacked layout when narrower. |

The three values side by side, each run on the demo fleet in the same 1300-pixel terminal (click one for full size). `"auto"` is resized across 100 columns while it runs:

| `--picker-layout stacked` | `--picker-layout side-by-side` | `--picker-layout auto` |
| --- | --- | --- |
| [![stacked: the Host detail below the Host list](assets/demos/picker_layout_stacked.gif)](assets/demos/picker_layout_stacked.gif) | [![side-by-side: the Host detail in a pane to the right of the Host list](assets/demos/picker_layout_side-by-side.gif)](assets/demos/picker_layout_side-by-side.gif) | [![auto: side by side while the terminal is wide, stacked when it is resized below 100 columns](assets/demos/picker_layout_auto.gif)](assets/demos/picker_layout_auto.gif) |

With `"auto"` the width is checked on every frame, so resizing the window switches between the two. The side-by-side Layout puts the Host list on the left, as wide as the longest Host name needs (at least 20 columns, at most about 40% of the width), then a divider, then the Host detail pane. The Host list gets the full height, and the tiles flow within the pane using the pane's width and height, in the Tile flow below.

```
 │ ❯ web prod█
 │   3/3
 │ ▌ web-01.prod.example.com │ ╭─────────────────────────╮ ╭──────────────────────────╮
 │   web-02.prod.example.com │ │  CHEF                   │ │  GCP  STALE              │
 │   web-03.prod.example.com │ ╰─────────────────────────╯ ╰──────────────────────────╯
 │ enter: connect  esc: cancel
```

The rest of this page describes the Stacked layout; the side-by-side Layout shows the same parts.

## Selection styles

The `picker_selection` setting picks how the Host list draws the Selection, the Host that Enter connects to. Try one for a run with `hh --picker-selection NAME`.

| `picker_selection` | Look |
| --- | --- |
| `"marker"` (default) | A `▌` at the left of the row. |
| `"bar"` | The whole row filled with the accent colour, with a `▶` at its left. |
| `"focus"` | A `❯` at the left, the row bold, and every other row faint. |
| `"tint"` | The whole row tinted, with a `▶` at its left and `⏎ connect` at its right. The hint is left out when the row has no room for it. |
| `"arrows"` | The whole row tinted between a `▶` and a `◀`, and the Key hints name the Host: `enter: connect to web-01.prod.example.com`. |

The five styles side by side, each run on the demo fleet with the Selection moved down three rows (click one for full size):

| `--picker-selection marker` | `--picker-selection bar` | `--picker-selection focus` | `--picker-selection tint` | `--picker-selection arrows` |
| --- | --- | --- | --- | --- |
| [![marker: a ▌ at the left of the Selection's row](assets/demos/picker_selection_marker.gif)](assets/demos/picker_selection_marker.gif) | [![bar: the Selection's row filled with the accent colour](assets/demos/picker_selection_bar.gif)](assets/demos/picker_selection_bar.gif) | [![focus: the Selection bold with a ❯, every other row faint](assets/demos/picker_selection_focus.gif)](assets/demos/picker_selection_focus.gif) | [![tint: the Selection's row tinted, with ▶ and ⏎ connect](assets/demos/picker_selection_tint.gif)](assets/demos/picker_selection_tint.gif) | [![arrows: the Selection's row tinted between ▶ and ◀, the Key hints naming the Host](assets/demos/picker_selection_arrows.gif)](assets/demos/picker_selection_arrows.gif) |

Every style works at any terminal width and in both Layouts. Only the Selection's row changes, except under `"focus"`, which dims the others.

## Highlight styles

The `picker_highlight` setting picks how the Highlight is drawn. Every style is bold or otherwise emphasised; only `"underline"` is meant for terminals and themes without colour. The styles are in two groups, static then animated, each in alphabetical order; the Theme modal cycles through them in that order. See every style in action in the [Highlight style gallery](highlight-gallery.md).

### Static

The look never changes.

| `picker_highlight` | Look |
| --- | --- |
| `"amber"` | Amber, bold, underlined. |
| `"aurora"` | Gradient from green through teal and blue to violet. |
| `"cyan"` | Cyan, bold, underlined. |
| `"ember"` | Gradient from red through orange to gold. |
| `"ocean"` | Gradient from deep blue through cyan to seafoam. |
| `"orchid"` | Pink text on a dim purple background. |
| `"pill"` | Dark text on a yellow background. |
| `"sunset"` | Gradient from purple through pink and orange to yellow, one colour per character. |
| `"underline"` (default) | Bold and underlined. |

### Animated

The Picker redraws these on its own, so they change over time.

| `picker_highlight` | Look |
| --- | --- |
| `"barber"` | Red, white and blue stripes rolling along the text. |
| `"binarypath"` | Streams of red 0s and 1s build the match, every character at once, then it settles in red, pink and pale. About a second and a half, then a short rest and again. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"blackhole"` | A fall into a black hole, about every two seconds. The match brightens from blue toward white as you speed up, then the tide pulls each character toward the middle of the match, the ends first: it is drawn out into a line, reddens and goes dark. One star is left at the middle, and fades. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"borealis"` | The `"aurora"` gradient, moving along the text. |
| `"candle"` | A warm orange glow that wavers smoothly. |
| `"comet"` | A white-hot head with a fading orange tail, looping along the text. |
| `"crt"` | A band of light rolls along the text in teal and white, with each character flickering a little, like a scan line on an old monitor. |
| `"cursor"` | A deep green block cursor bouncing along the matched characters only, which are bold green. Unmatched characters are never covered. |
| `"decrypt"` | The matched characters scramble into random symbols, then decrypt one by one into the text, settling in the `"sunset"` colours (lilac, coral, gold). About four seconds, then two seconds with the text settled, and again. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"disco"` | Every character jumps to a new hue about four times a second. |
| `"drip"` | The same melt drawn in braille: each matched character drips away as a braille cell that loses its top row of dots (`⣿⣶⣤⣀⡀`), from pale ice blue through sky blue to navy, then rises again. Same timing as `"melt"`. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"fade"` | The whole match in one bold colour that slowly darkens from white to dark grey over about three seconds, then brightens again quickly. Unmatched characters are never touched. |
| `"fire"` | Every character flickers between red and gold. |
| `"frost"` | Icy blue shimmer with white sparkles. |
| `"gilded"` | Gold, with a white glint that sweeps past now and then. |
| `"glitch"` | Cyan, with a few characters glitching magenta or white. |
| `"heartbeat"` | The match beats twice, then rests, in red and pink. |
| `"lava"` | The `"ember"` gradient, moving the other way. |
| `"lightning"` | Dim storm blue with sudden white flashes. |
| `"marquee"` | Chaser lights running along the text. |
| `"matrix"` | Green code rains down over the match and resolves into the text, which settles in greens from dark to pale mint. About two seconds, then a short rest and again. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"melt"` | Every matched character melts from the top down, about every five seconds. Each one sinks into a bar that gets lower (`▇▆▅▄▃▂▁`) until it is gone, easing in so it sags and then drops, and darkens from pale lilac through violet to deep indigo. Characters let go at their own times, loosely from left to right, and stay gone for a moment before they rise again. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"neon"` | A pink sign that now and then flickers dim. |
| `"pacman"` | A red ghost (`ᗣ`) crosses the matched characters from left to right, and about a second later Pac-Man (`ᗧ`, mouth always open) follows it. The few characters behind each glow red or yellow and cool back to blue. Then the same again from right to left, the two directions taking turns. The glyphs hop from one matched character to the next and replace the characters under them but the width never changes; unmatched characters are never touched. The Source tiles run the same chase over their matched characters. |
| `"plasma"` | Two drifting sine waves interfering, in every hue. |
| `"pulse"` | The whole match breathes between dim violet and gold. |
| `"radar"` | A green phosphor sweep passes over the match, each character glowing white-hot as it passes and fading to dark green behind it. |
| `"rainbow"` | Every hue, moving along the text. |
| `"ripple"` | Rings of light spreading from the middle of the match. |
| `"scanner"` | A white spotlight sweeps back and forth across a violet match. |
| `"shimmer"` | The `"sunset"` gradient, moving along the text about twelve steps a second. |
| `"shuriken"` | A _shuriken_ (SHOOR-ih-ken) is a hand-thrown star-shaped blade. Matched characters in deep blue. Every three seconds or so a spinning star flies in from the right and lodges just past the end of the Host name, the matched characters flash blood red and cool back to blue, and an underline sweeps along them from the end of the name to the start. The star is drawn only in the cells a Host list row has free, so a name that fills its row gets no star. Source tiles show the blue, underlined, without the star. |
| `"sparkle"` | Amber, with characters twinkling white. |
| `"spinline"` | A bare light-green spinner glyph (`─ \ │ /`) bouncing along the matched characters only, which are bold green, drawn in place of the matched character it is on. It moves one match about every 0.1 second and turns one frame each step: clockwise heading right, counterclockwise heading left. Unmatched characters are never covered. |
| `"stardust"` | Violet with gold and white stars. |
| `"sweep"` | A bright edge sweeps over the match and leaves it settled in blue, ice blue and white. About three and a half seconds, then a short rest and again. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"synthwave"` | Gradient from pink through purple to blue, moving along the text. |
| `"tide"` | The `"ocean"` gradient, moving along the text. |
| `"toxic"` | Gradient from lime through green to violet, moving along the text. |
| `"unstable"` | The match shakes itself apart and snaps back together, settling in red, orange and cream. About three and a half seconds, then a short rest and again. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"vhstape"` | The match tears and rewinds like a worn VHS tape, then settles in pink, violet and cyan. About eleven seconds, then a short rest and again. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched. |
| `"wave"` | A swell of gold brightness travelling along the text. |

The animated styles redraw the screen on a tick while the Picker is open. The flickering ones (`"disco"`, `"neon"`, `"glitch"`, `"sparkle"`, `"fire"`, `"lightning"`, `"stardust"`) change at most about six times a second, but pick a steady style if flicker bothers you. `"binarypath"`, `"decrypt"`, `"matrix"`, `"sweep"`, `"unstable"` and `"vhstape"` play an effect over the match, rest briefly and play it again, for as long as the Picker is open, and `"crt"` flickers a little; pick a steady style if that bothers you. Each row plays its own glyphs, even where the matched text is the same. `"shuriken"` flashes red every three seconds or so, and `"blackhole"` replaces the matched characters with lines and then blanks them about every two seconds, for as long as the Picker is open; pick a steady style if that bothers you. `"fade"` darkens the match to dark grey about every three seconds; on a dark theme the match is hard to see at its darkest, so pick a steady style if that bothers you. `"pacman"` keeps two glyphs crossing the match, covering the characters under them, for as long as the Picker is open; pick a steady style if that bothers you. `"melt"` and `"drip"` replace the matched characters with bars or braille dots and then blank them, about every five seconds, for as long as the Picker is open; pick a steady style if that bothers you. On a dark theme the last steps of both are hard to see.

Gradients need a colour terminal; on fewer colours the terminal approximates them.

## Layout

The Picker appears only when a Query matches more than one Host and stdin is a terminal. One match connects directly; no match exits with "no match". Without a terminal, the matching FQDNs are printed instead, one to a line.

```
 ┌─ Picker (full screen, drawn on stderr) ───────────────────────────────────────┐
 │ ❯ web prod█                                       ← Query line (prompt, Query, Caret)
 │   3/3                                             ← Match count
 │ ▌ web-01.prod.example.com                         ← Host list, Selection (▌ marker)
 │   web-02.prod.example.com                         ←   other Hosts, Highlight on matched chars
 │   web-03.prod.example.com
 │                                                   ← blank separator
 │ ╭─────────────────────╮ ╭────────────────────────╮    ← Host detail: Source tiles; the Selection row names the Host
 │ │  CHEF               │ │  GCP  STALE            │    ← Tile strip: Source tiles, one per Source/Scope
 │ │                     │ │                        │    ←   Tile badge, then a blank line
 │ │ environment prod    │ │ environment production │    ←   Tile rows: the Source's rows, in
 │ │ last_run 4m ago     │ │ os debian-12           │    ←   config order
 │ │ policy_group stable │ │ labels                 │
 │ │                     │ │ ╭────────────────────╮ │    ←   Row group (nested box)
 │ │                     │ │ │ team storage       │ │
 │ │                     │ │ ╰────────────────────╯ │
 │ ╰─────────────────────╯ ╰────────────────────────╯    ←   in the strips flow, tiles in a strip share a height
 │ ╭─────────────╮
 │ │  INVENTORY  │                                       ← next Tile strip: tiles that did not fit across
 │ │             │
 │ │ a 1         │
 │ ╰─────────────╯
 │ +1 more sources                                   ← Overflow line (no room for another strip)
 │ gcp/acme-prod sync failed 3h ago, last succeeded 2d ago: credentials expired…  ← Footer (only when there is a warning)
 │ enter: connect  esc: cancel  ?: help              ← Key hints
 └───────────────────────────────────────────────────────────────────────────────┘
```

While a Sync is running (one you started with `hh sync`, one a run started in the background, or a scheduled one), the Stale warning in the Footer ends with `(syncing)`. The Picker looks every 2 seconds. When the Sync ends it reloads the Hosts, tiles and warning, and keeps the Selection on the same Host if it is still listed. If the Sync fails, the warning comes back without `(syncing)`. With nothing Stale, or with `warn_stale = false`, the Footer stays empty. `hh search` and `hh <query>` that do not open the Picker show nothing about it.

Source tile colour follows the Source type (GCP blue, Chef orange, inventory green, Relbase cyan, other grey). A Stale tile has a grey border and a red STALE mark after the Tile badge. A tile draws its Source's addresses, except a `name` address that only repeats the Observation's own name (Relbase and inventory Observations carry one: it is the Observation's name, which the Host already carries as its name or an alias, not an address worth a row); then its stored rows in config order, with no sorting (a multi-valued one as a single row with its values joined by `, `). A Row group counts as one row for the "+N more fields" line, and a group with no lines is left out. Rows that share a `group` draw in one nested box, placed where its first row sits, with the group as its heading and one key and value per line, styled like any other row (the Example config groups GCP's labels under `labels` and gives each Relbase database its own group, headed by its key, with `db`, `tablet_type`, `keyrange` and `vttablet_port`).

![The Host detail of web-03, whose GCP tile has a labels Row group beside its Chef and inventory tiles, then of a Relbase host, whose tile has one Row group for each database.](assets/demos/nested_groups.gif)

## Tile flows

The `tile_flow` setting picks how the Source tiles are arranged. It applies in both Layouts, using the width and height the Host detail has in that Layout. Besides the `--tile-flow` flag there is no toggle key.

One host seen by eight Sources, drawn with each flow in the same terminal (click one for full size); every flow ends in a "+N more sources" line:

| `--tile-flow strips` | `--tile-flow columns` | `--tile-flow packed-columns` |
| --- | --- | --- |
| [![strips: Tile strips whose tiles share a height](assets/demos/tile_flow_strips.gif)](assets/demos/tile_flow_strips.gif) | [![columns: every tile at the size it needs, in columns filled in tile order](assets/demos/tile_flow_columns.gif)](assets/demos/tile_flow_columns.gif) | [![packed-columns: columns of balanced height, a small tile filling a gap](assets/demos/tile_flow_packed-columns.gif)](assets/demos/tile_flow_packed-columns.gif) |

| `tile_flow` | Flow |
| --- | --- |
| `"strips"` (default) | Tile strips, as drawn above: tiles in a strip share the height of the tallest. |
| `"columns"` | Tile columns, greedy: every tile at its own size; fill a column downward, then start the next column to the right. |
| `"packed-columns"` | Tile columns of balanced height, with backfill. |

In both column flows a tile is as wide and as tall as its content needs (a tile taller than the space is cut with "+N more fields", and none is drawn below the minimum height), tiles in a column have no gap rows between them, and columns are one cell apart. Tiles are placed in the fixed tile order (inventory, chef, gcp, relbase, then Source name, Scope, name), so an inventory tile is top-left. Tiles that cannot be placed are counted in a dim "+N more sources" line under the columns.

`columns` fills the first column to the full height; when the next tile does not fit in what remains, it starts a new column. If the new column does not fit across, that tile and every later one are left out, so tiles never reorder.

```
 ╭─────────────────────────╮ ╭──────────────────────╮
 │  CHEF                   │ │  INVENTORY           │
 │ ...                     │ │ ...                  │
 ╰─────────────────────────╯ ╰──────────────────────╯
 ╭───────────────────────────────╮ ╭────────────────────╮
 │  GCP                          │ │  MONITORING        │
 │ ...                           │ ╰────────────────────╯
 ╰───────────────────────────────╯
 +2 more sources
```

`packed-columns` first finds the smallest column height, from the tallest tile up to the available height, at which every tile can be placed; if none does, it uses the full height. It then places each tile in tile order in the first column, left to right, with room for it and no narrower than the tile (the last column may widen if it still fits across), else in a new column; a tile that fits nowhere is left out. A later, smaller tile can therefore land in a gap under an earlier column, so tiles are not strictly in tile order in this flow.

```
 ╭─────────────────────────╮ ╭──────────────────────╮ ╭────────────────────╮
 │  CHEF                   │ │  GCP                 │ │  AWS               │
 │ ...                     │ │ ...                  │ │ ...                │
 ╰─────────────────────────╯ │ ...                  │ ╰────────────────────╯
 ╭────────────────────╮      │ ...                  │ ╭────────────────────╮
 │  INVENTORY         │      ╰──────────────────────╯ │  VAULT             │
 │ ...                │      ╭────────────────────╮    │ ...                │
 ╰────────────────────╯      │  MONITORING        │    ╰────────────────────╯
                             ╰────────────────────╯
```

## Space priority

In the side-by-side Layout the Host list is not squeezed by the Host detail, so the last item below does not apply: the list uses every line between the Query line and the Footer. When the terminal is short, content is dropped in this order. The Query line always stays, and the Selection stays from 2 lines up.

1. Tile rows (cut, with "+N more fields")
2. Tiles (cut, with "+N more sources")
3. The rest of the Host detail
4. Host list rows, down to the Selection (the list prefers 3 rows)
5. The Match count (below 4 lines)
6. The Key hints (below 3 lines)

So 1 line draws the Query line only (no room for the Selection), 2 lines the Query line and Selection, 3 lines the Query line, Selection and Key hints, and 4 lines add the Match count.

Each tile is as wide as its content needs (badge, rows, Row groups, plus border and padding), left-aligned, and capped at about half the width (never below 20 columns, so a tile stays readable in a narrow pane); past the cap, values wrap under the field name and are then clipped. In the `strips` flow, tiles that do not fit across flow into a further Tile strip below, in the same order, so the first Source in tile order stays leftmost, and tiles in a strip share a height. The first strip gets the height it needs and never shrinks for a later one; a later strip is drawn only if it fits at the minimum tile height in what remains, otherwise "+N more sources" is shown. A line is kept back for that note whenever tiles would be left out, even if it costs the last strip a row; only when the first strip is already at the minimum height is the note left out. The column flows keep the same note rule against the full height: a line is kept back whenever tiles would be left out, unless that leaves less than the minimum tile height for tiles.

## Keys

| Key | Effect |
| --- | --- |
| type, Backspace, Delete | edit the Query; the Host list re-runs Search on every edit |
| Left / Right (Ctrl-B / Ctrl-F), Home / End (Ctrl-A / Ctrl-E) | move the Caret |
| Ctrl-Left / Ctrl-Right, Alt-Left / Alt-Right, Alt-B / Alt-F | move the Caret by word (letters and digits) |
| Ctrl-W | delete the term before the Caret (whitespace-delimited) |
| Ctrl-U / Ctrl-K | delete from the Caret to the start / end of the Query |
| Ctrl-D | delete the character under the Caret |
| Up / Down (Ctrl-P / Ctrl-N) | move the Selection |
| PgUp / PgDn | move the Selection by one page of Host list rows; stops at the first or last Host |
| Tab / Shift-Tab | complete the Filter term at the Caret, then step to the next / previous Choice; see [Completion](#completion-box) |
| Enter | choose the Selection and Connect |
| `?`, F1 | open the [Help box](#help-box) (`?` only while the Query is empty) |
| Ctrl-T, F2 | open the [Theme modal](#theme-modal) |
| F3, Ctrl-O | print the [Search command](#search-command) and exit 0 |
| Esc, Ctrl-C | cancel: "no host chosen", exit code 1 |

### Keys are assigned in a pattern

Function keys carry every action that is not editing the Query: F1 help, F2 theme, F3 the Search command. A Ctrl-letter alias is added only where a free one reads well (Ctrl-T for theme, Ctrl-O for output), because terminal multiplexers and some terminals take Ctrl combinations. Alt-letter is for Query-editing variants (Alt-B and Alt-F move by word). Ctrl-H, I, J, M and `[` are Backspace, Tab, Enter and Esc to a terminal, and Ctrl-S, Q, Z, `\` and L have terminal meanings, so none of them is bound.

## Search command

F3 or Ctrl-O leaves the Picker without connecting and prints, on stdout, the `hh search` command line for the Query as typed, then exits 0. Nothing goes to stderr: unlike Esc, it is not a cancel.

```text
$ hh                                  # narrow with env:prod !web, press F3
hh search env:prod '!web'
```

Paste the line, or add a pipe: `hh search env:prod '!web' | xargs -I{} ssh {} uptime`.

![Narrowing to policy_group:prod !web in the Picker and pressing Ctrl-O prints the Search command, which then runs and pipes its names into wc.](assets/demos/search_command.gif)

Each Term is shell-quoted only when the shell would read it differently: `!env:prod`, `env:*` and `env:*$` are single-quoted; `env:prod` and `policy_name=web-app` are not. An empty Query prints `hh search`, which lists every Host. With the Completion box open, the typed Query is printed, not the Choice preview. The Help box and Theme modal take the key and do nothing. The Picker draws on stderr, so `$(hh)` captures only the command. `hh --config FILE` and the Setting flags are not copied into the line.

## Shell integration

A command cannot write to your prompt, so `hh shell-init` prints shell code that does it for you. Add one line to `~/.zshrc` or `~/.bashrc`:

```sh
eval "$(hh shell-init zsh)"     # or bash
```

That defines `hhq [terms...]`. It opens the Picker (over the Terms, if you give any) and leaves the Search command on your next prompt, ready to run or to edit and extend with a pipe. Enter on a Host in this Picker puts `hh <host>` on the prompt instead of connecting, because the shell is holding stdout. Esc leaves things as they were. In bash, `hhq` opens the line for editing with `read -e -i` and runs it on Enter; that needs bash 4 or later, so on the bash 3.2 that macOS ships it prints the line.

To open the Picker from a line you are already typing, bind a key with `--key`:

```sh
eval "$(hh shell-init zsh --key '^X^H')"
```

The Picker opens with the Terms of the `hh search` line on the prompt, and the line it prints replaces that one. Flags and a pipe after the Terms stay: `hh search web | xargs -I{} ssh {} uptime` keeps its `xargs` when you change `web`. A prompt that is not an `hh search` line opens an empty Picker. Esc leaves the line as typed. The widget needs bash 4 or later too, so on macOS bash 3.2 `--key` binds nothing (install a newer bash, or use zsh). No key is bound unless you pass `--key`, because every common one is taken (Ctrl-G cancels and Ctrl-O runs the line in both shells); `^X^H` is free in zsh and bash. Write the key as `^X^H` in either shell; bash gets it as `\C-x\C-h`.

The functions call `hh __pick`, an internal command that always opens the Picker, even over one match or none, and prints one line. It needs a terminal.

## Help box

`?` (while the Query is empty) or F1 opens the Help box over the Picker: a centred box titled "Keyboard shortcuts", listing the keys in four groups (Choose, Move, Complete, Edit the Query). It takes two columns when the terminal is wide enough and is cut to the lines that fit when it is short. The last Key hint reads `?: help` while the Query is empty and `F1: help` once something is typed, because `?` then goes into the Query; it is hidden while the Completion box is open. Esc, Ctrl-C, F1, `?` or `q` closes the box, and every other key does nothing while it is open.

## Theme modal

Ctrl-T or F2 opens the Theme modal over the Picker, so the Tile flow, Layout, Selection style, Highlight style, Tab completion and Empty Choice mode can be tried without editing the config file. It has a row for each of `tile_flow`, `picker_layout`, `picker_selection`, `picker_highlight`, `picker_autocomplete` and `picker_empty_choices`, and a `●` marks every row that differs from when it opened.

| Key | Effect |
| --- | --- |
| Up / Down, Shift-Tab / Tab | focus the previous or next row |
| Left / Right | the previous or next value of the focused row, wrapping at either end; the Picker behind the modal changes at once, an Animated Highlight included |
| PgUp / PgDn | eight values back or on, for the long `picker_highlight` list |
| R | put every row back to its value when the modal opened, and stay open |
| Esc, Ctrl-C, Ctrl-T, F2 | put every row back and close the modal; the Picker is not cancelled |
| Enter | save and close |

Enter writes into the config file, editing its text so comments and other keys stay as they were: an active `key = value` line gets the new value, else the first commented-out `#key = value` line becomes the Setting, else the line is added to `[settings]` (which is added to a config that has none). Only rows that differ from when the modal opened are written, so a Setting a `--picker-*` flag set for this run is saved only if it was changed in the modal. The file is checked with the same validation as at startup before it replaces the old one; if that fails, or the file cannot be written, the modal stays open and says why. A config that is a symlink is written through the link. With no change, Enter just closes the modal.

## Filter terms

A Filter term is `field:value` or `field=value`. The two separators are interchangeable (`group=web` and `group:web` match the same Hosts), and the first one in the Term splits the field from the value. There is no escape: `url:http://x` has the field `url`, `a=b:c` has the field `a` and the value `b:c`, and `a:b=c` has the field `a` and the value `b=c`. Search, Highlight, the unknown-key hint and the Completion box's Choices all read a Term this way. A Query may mix both separators. A Term with a field but no value yet (`env:`, `group=`, `env:$`) is ignored: it constrains nothing, so a Query made only of such Terms matches every Host. A Term with no field (`:foo`) is a Free term.

## Completion box

With `picker_autocomplete` on (the default), Tab completes the Filter term before the Caret, when the Caret is at the end of that term. A grid box under the Query line lists the choices (three columns of up to six rows, one page at a time), and the Host list previews the highlighted one. Nothing is offered while you type: `na` should find `name-01`, not offer `name:`.

![Tab offers every key, then the values of region: with counts that drop once policy_group:prod narrows the Hosts; with --no-picker-autocomplete, Tab opens no box.](assets/demos/picker_autocomplete.gif)

| Term typed | Choices |
| --- | --- |
| empty | every key |
| `re` | keys with that prefix, shown as `region:` |
| `region:` or `region=` | every value of that key |
| `region:e` | values starting with `e`, then values containing it |

Matching ignores case, and the key and separator stay as typed. A value choice is drawn without its closing `$`, but taking it puts `$` in the Query (`region:us-east4$`), so it keeps exactly the Hosts its count is of: `policy_group:prod$` does not keep `preprod`. The one choice drawn with its `$` is the literal value `*` (`region:*$`), which would otherwise read as the any-value term. Delete the `$` to match as a substring. A value that itself ends in `$` is offered with one more (`price$` becomes `price$$`, which the parser reads as the value `price$`). A value that is already whole, or contains whitespace, is not offered. A negated key (`!reg`) completes like a positive one, to `!region:` and then its values, and `*` is never offered: type `!region:*` to find Hosts without a `region`. Keys are `name`, `source` and `addr`, row label keys; values are found the way Search finds the key, so `policy_name:` offers the values of the row `policy_name`. `name` and `addr` offer no values; `source` offers Source names and types. Each choice shows how many Hosts have it **and** are kept by the rest of the Query (every Term except the one being completed, wherever the Caret is), most common first. With `env:prod` typed, `region:` counts only the `env:prod` Hosts. A choice no kept Host has is an Empty Choice; `picker_empty_choices` sets how it is shown (see [configuration.md](configuration.md)). Selecting one works as for any choice, and its Host list preview is empty.

| `picker_empty_choices` | Empty Choices in the box |
| --- | --- |
| `"dim"` (default) | Faint, after the others. |
| `"hide"` | Left out; if every choice is empty the box does not open. |
| `"keep"` | Shown like any other choice. |

The Query `prod platform_version:` under each value (click one for full size). 18.04 is an Empty Choice. Under `hide`, `app canary:` has only empty choices, so Tab opens no box:

| `--picker-empty-choices dim` | `--picker-empty-choices hide` | `--picker-empty-choices keep` |
| --- | --- | --- |
| [![dim: 18.04 faint, after 22.04 and 20.04](assets/demos/picker_empty_choices_dim.gif)](assets/demos/picker_empty_choices_dim.gif) | [![hide: 18.04 left out; app canary: opens no box](assets/demos/picker_empty_choices_hide.gif)](assets/demos/picker_empty_choices_hide.gif) | [![keep: 18.04 shown like any other choice](assets/demos/picker_empty_choices_keep.gif)](assets/demos/picker_empty_choices_keep.gif) |

The setting only matters while `picker_autocomplete` is on; with it off there is no box.

| State | Key | Effect |
| --- | --- | --- |
| box closed | Shift-Tab | nothing |
| box closed | Tab | no choices: nothing. One choice: take it. Several: grow the term to what they all share (`reg` becomes `region`; `region:` and `region=` are not grown, and the `$` of a value choice is never part of what they share), then open the box |
| box open | Tab, Down (Ctrl-N) / Shift-Tab, Up (Ctrl-P) | next / previous choice, wrapping |
| box open | Right / Left | next / previous column, same row (the last choice of a shorter column) |
| box open | PgDn / PgUp | a page of 18 choices; does not page the Host list |
| box open | Enter | take the choice: a key becomes `region:` and the box reopens on its values; a value, which ends in `$`, gets a trailing space |
| box open | Esc | close the box (a second Esc cancels the Picker) |
| box open | type, Backspace | edit the Query; the box narrows in place and selects its first choice |
| box open | any other Caret move (Home, Alt-Left, Ctrl-A, ...) | close the box; a key that moves nothing, such as Home at the start, leaves it open |
| box open | Ctrl-C | cancel the Picker |

```
 ❯ web region:
   us-central1           europe-west1          asia-east2
   us-east1              europe-west2          asia-northeast1
 ▌ us-east4              europe-west3          asia-south1
   us-east5              europe-west4          asia-southeast1
   us-west1              europe-north1         australia-southeast1
   us-west2              asia-east1            southamerica-east1
   region:us-east4 · 36 hosts · 3/18 · type to narrow
   6/6  · previewing region:us-east4
 ▌ host-01 ...
```

Below 12 lines the box is one dim line (`region:us-east4 · 3/18 · tab: next`); below 6 lines nothing is drawn, but the keys still work. While the box is open the Host list, Highlight, Host detail and Match count are drawn for the Query with the selected choice in place of the term; Esc or a Caret move restores the typed Query's results and the Selection the Host list had. The Key hints read `enter: connect  esc: cancel  tab: complete`, and `tab: next  enter: accept  esc: close` while the box is open.

## Flow

```mermaid
flowchart TD
    A["hh [query...]"] --> B[Search the Cache]
    B -->|no match| X1[exit: no match]
    B -->|one match| E
    B -->|several, no terminal| X2[print the Names list, exit: refine the query]
    B -->|several, terminal| C[Picker]
    C -->|type| C
    C -->|Up/Down| C
    C -->|Esc / Ctrl-C| X3[exit: no host chosen]
    C -->|Enter| E[Resolve ssh command]
    E --> F[Connect: run ssh]
```

Other commands (`sync`, `search`, `sources`) print plain text and have no screen layout.
