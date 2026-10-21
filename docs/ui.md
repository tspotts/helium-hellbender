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
 │ ╭───────────────────────╮ ╭───────────────────────╮
 │ │ GCP                   │ │ CHEF  STALE           │       ← Source tiles, one per Source/Scope
 │ │ gcp / my-project      │ │ chef / chef.example   │       ←   Tile badge, Tile title
 │ │                       │ │                       │
 │ │ ★ os linux            │ │ · os ubuntu           │       ←   Tile rows: ★ Winning value,
 │ │ ★ internal 10.0.0.4   │ │ ★ environment prod    │       ←   · overridden value
 │ │ ★ labels              │ │ +2 more fields        │       ←   Overflow line (rows cut)
 │ │ ╭───────────────────╮ │ ╰───────────────────────╯
 │ │ │ role:web          │ │                                 ← Labels group (nested box)
 │ │ ╰───────────────────╯ │
 │ ╰───────────────────────╯
 │ +1 more sources                                   ← Overflow line (tiles cut)
 │ 1 scope(s) stale: results may be outdated (run sshf sync)  ← Footer (only when there is a warning)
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

Tiles are at least 26 columns wide, and tiles that do not fit the width are summarised rather than squeezed.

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
    A["sshf [query...]"] --> B[Search the Cache]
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
