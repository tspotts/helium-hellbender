# Picker UI reference

Labels use the terms in [GLOSSARY.md](../GLOSSARY.md#picker-ui). Layout comes from `internal/picker/view.go`.

## Layout

The Picker appears only when a Query matches more than one Host and stdin is a terminal. One match connects directly; no match exits with "no match". Without a terminal, a table is printed instead.

```
 ┌─ Picker (full screen, drawn on stderr) ───────────────────────────────────────┐
 │ ❯ web prod█                                       ← Query line (prompt, Query, Caret)
 │   3/3                                             ← Match count
 │ ▌ web-01.prod.example.com                         ← Host list, Selection (▌ marker)
 │   web-02.prod.example.com                         ←   other Hosts, Highlight on matched chars
 │   web-03.prod.example.com
 │                                                   ← blank separator
 │ web-01.prod.example.com  aka web-01, w1           ← Host detail: Host header (FQDN + aliases)
 │ ★ value this Host uses  · value another Source overrode   ← Legend
 │ ╭─────────────────────────╮ ╭──────────────────────────╮
 │ │  CHEF                   │ │  GCP  STALE              │  ← Tile strip: Source tiles, one per Source/Scope
 │ │ chef / chef.example.com │ │ gcp / proj               │  ←   Tile badge, Tile title
 │ │                         │ │                          │
 │ │ ★ environment prod      │ │ · environment production │  ←   Tile rows: ★ Winning value,
 │ │ ★ last_run 4m ago       │ │ ★ os debian-12           │  ←   · overridden value
 │ │ ★ policy_group stable   │ │ ★ labels                 │
 │ │                         │ │ ╭──────────────────────╮ │  ←   Labels group (nested box)
 │ │                         │ │ │ team=storage         │ │
 │ │                         │ │ ╰──────────────────────╯ │
 │ ╰─────────────────────────╯ ╰──────────────────────────╯  ←   tiles in a strip share a height
 │ ╭─────────────╮
 │ │  INVENTORY  │                                           ← next Tile strip: tiles that did not fit across
 │ │ inv / s     │
 │ │             │
 │ │ ★ a 1       │
 │ ╰─────────────╯
 │ +1 more sources                                   ← Overflow line (no room for another strip)
 │ 1 scope(s) stale: results may be outdated (run hh sync)  ← Footer (only when there is a warning)
 │ enter: connect  esc: cancel                       ← Key hints
 └───────────────────────────────────────────────────────────────────────────────┘
```

Source tile colour follows the Source type (GCP blue, Chef orange, inventory green, other grey). A Stale tile has a grey border and a red STALE mark after the Tile badge.

## Space priority

When the terminal is short, content is dropped in this order. The Query line, Match count, Key hints and Selection always stay.

1. Tile rows (cut, with "+N more fields")
2. Tiles (cut, with "+N more sources")
3. Legend, then the rest of the Host detail
4. Host list rows, down to the Selection (the list prefers 3 rows)

Each tile is as wide as its content needs (badge, title, rows, Labels group, plus border and padding), left-aligned, and capped at about half the width (never below 20 columns, so a tile stays readable in a narrow pane); past the cap, values wrap under the field name and are then clipped. Tiles that do not fit across flow into a further Tile strip below, in the same order, so the highest-priority Source stays leftmost. Tiles in a strip share a height. The first strip gets the height it needs and never shrinks for a later one; a later strip is drawn only if it fits at the minimum tile height in what remains, otherwise "+N more sources" is shown. A line is kept back for that note whenever tiles would be left out, even if it costs the last strip a row; only when the first strip is already at the minimum height is the note left out.

## Keys

| Key | Effect |
| --- | --- |
| type, Backspace, Delete | edit the Query; the Host list re-runs Search on every edit |
| Left / Right (Ctrl-B / Ctrl-F), Home / End (Ctrl-A / Ctrl-E) | move the Caret |
| Ctrl-Left / Ctrl-Right, Alt-B / Alt-F | move the Caret by word (letters and digits) |
| Ctrl-W | delete the term before the Caret (whitespace-delimited) |
| Ctrl-U / Ctrl-K | delete from the Caret to the start / end of the Query |
| Ctrl-D | delete the character under the Caret |
| Up / Down (Ctrl-P / Ctrl-N) | move the Selection |
| Enter | choose the Selection and Connect |
| Esc, Ctrl-C | cancel: "no host chosen", exit code 1 |

## Flow

```mermaid
flowchart TD
    A["hh [query...]"] --> B[Search the Cache]
    B -->|no match| X1[exit: no match]
    B -->|one match| E
    B -->|several, no terminal| X2[print table, exit: refine the query]
    B -->|several, terminal| C[Picker]
    C -->|type| C
    C -->|Up/Down| C
    C -->|Esc / Ctrl-C| X3[exit: no host chosen]
    C -->|Enter| E[Resolve ssh command]
    E --> F[Connect: run ssh]
```

Other commands (`sync`, `search`, `sources`) print plain text and have no screen layout.
