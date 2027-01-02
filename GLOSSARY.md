# helium-hellbender

A single-user CLI (the `hh` binary) that aggregates host and server metadata from several sources into a local cache, so a Linux sysadmin can search for a host and ssh to it without knowing its FQDN.

## Language

**hh**:
The command-line program the admin runs; the binary and the name it answers to in a terminal.
_Avoid_: helium-hellbender (that is the project), the tool, the app

**helium-hellbender**:
The project that builds `hh`: the repository, its releases and its documentation. It is how the program introduces itself in version output.
_Avoid_: hh (that is the command), the product

**Host**:
A server the admin can ssh to: the merge of every Observation that refers to the same machine, with a display name, aliases, Addresses and metadata. A Host with no Address is unaddressed.
_Avoid_: Server, node, machine, system

**FQDN**:
A Host's fully qualified domain name, used as its display name when any Source knows one. A dotted name beats a short one; among dotted names the one from the earliest Source in Source order wins, whatever the Source type and however many dots the names have. A name that renders empty takes no part. The other names stay as aliases. Connect prefers it over the Host's IP addresses.
_Avoid_: Hostname, display name

**Source order**:
The order of the `[[source]]` entries in the config file, earlier first. It is the only precedence between Sources: an earlier entry's name and Addresses outrank a later one's. It is not the tile order, which is fixed by Source type and only arranges the Host detail.
_Avoid_: Priority, rank, tile order (that arranges the screen)

**Tile order**:
The fixed order Source tiles take in the Host detail and in the `sources` array of `hh search --json`: by Source type (inventory, chef, gcp, relbase), then Source name, Scope and name. It arranges the screen only; Source order decides precedence.
_Avoid_: Source order (that is precedence), priority

**Source**:
An external place that knows about hosts: GCP, Ansible inventory, Chef or Relbase (the Source types). `hh` queries each directly and runs no tool of the Source's own. Each type's keys are in docs/configuration.md.
_Avoid_: Provider, backend

**Relbase**:
Etsy's registry of MySQL and Vitess database hosts, and a Source type. `hh` reads its `/mysqld` endpoint with one anonymous GET per Sync.

**Sync**:
The explicit act of pulling hosts from every Source into the Cache.
_Avoid_: Refresh, import, update

**Background Sync**:
A Sync that runs without the user waiting for it: the detached one `auto_sync` starts when a run finds a Scope Due, which fetches the Due Scopes, or a scheduled `hh sync` from cron, launchd or a systemd timer (docs/scheduled-sync.md). A failure reaches the user as the Stale warning on their next run.
_Avoid_: Background refresh, daemon

**Running Sync**:
A Sync that is under way right now, whether the user ran `hh sync`, a run started one in the background, or a schedule did. The Picker shows that one is running and, when it ends, reloads the Hosts and Scope statuses it shows. It says nothing about which Scopes the Sync has fetched so far.
_Avoid_: In-flight sync, active sync

**Cache**:
The local store of Hosts that search reads. Search never queries a Source directly. It can be cleared, which removes everything in it; every Scope is then Due, so the next Sync refills it.
_Avoid_: Database, index

**Search**:
Finding Hosts in the Cache by matching a Query against names, addresses and metadata.
_Avoid_: Lookup, find

**Names list**:
What `hh search` prints by default: the FQDN of each matching Host, one to a line, with nothing else, so it can be piped to another program.
_Avoid_: Output, results, plain output

**Long listing**:
The table `hh search --long` prints: a header, then each matching Host's FQDN, Addresses and Sources. It is for reading in a terminal; `--json` is for programs that need more than names.
_Avoid_: Table output, verbose output

**Connect**:
Starting an ssh session to a chosen Host.
_Avoid_: Login, jump

**Exec**:
Running one Remote command over ssh on every Host a Query matches, all at once up to a limit, and reporting a Result for each. Each Host is reached the way Connect would reach it. After a run it prints a summary on stderr: how many Hosts succeeded and a line for each that did not. It is not Connect, which opens one interactive session on one Host.
_Avoid_: Run, Execute, Parallel, Fan-out

**Remote command**:
The words after `--` in an Exec, which ssh runs on each Host. `hh` runs nothing of its own on a Host.
_Avoid_: Command (alone; it collides with the ssh invocation Connect resolves), payload

**Result**:
One Host's outcome of an Exec: it succeeded, the Remote command exited non-zero, the Host was unreachable (ssh failed, the Host has no Address, or the process exited 255: ssh's own failures and a Remote command's own exit 255 cannot be told apart), it timed out, it was interrupted, or it was Skipped (never started because `--fail-fast` stopped the run after a failure; not a failure by itself). An Exec does not keep the output in the Result: it goes to the output of the mode (line, group) or to the capture of the Joined output.
_Avoid_: Output, response, status

**Attempt**:
One start of ssh for one Host in an Exec. A Host has up to four Attempts by default (`--retries 3`), or one with `--retries 0`; another is started only when ssh exited 255 or could not be started. `--timeout` is counted for each Attempt, and a timed-out Attempt is never followed by another. The summary and the status report give the Attempt number of a Host that was retried.
_Avoid_: Try, run (alone)

**Joined output**:
What `hh exec --join` prints on stdout: a count of the Hosts and of the distinct Results, an index with a row for each group, then the Hosts grouped by identical Results (the kind of Result, the exit status, and the full stdout and stderr, captured apart), the largest group first, each group listing its Hosts once with the Result and what they printed. On a terminal the Hosts of a group are in columns, and otherwise one to a line; `--diff` shows a group's stdout as a diff against the biggest group's. It is for reading in a terminal, like the Long listing. The display of each stream is capped at 8 KiB with a marker, and the cap never changes which Hosts group together. A Host that was unreachable or timed out is never grouped with Hosts that ran.
_Avoid_: Summary (that is the count and the lines for failed Hosts that `hh exec` prints on stderr after every run), grouped output (`--group` is a different mode that prints a Host's output under one heading)

**Exec label**:
The name an Exec shows for a Host: in front of each line in line mode, in a group heading, in the Hosts of a Joined output group and in the summary. It is the Host's name, shortened by `-t` to the shortest dot-separated prefix that no other Host in the run shares, and hidden by `-a` in line mode. The code calls it `label` (`runner.Job.Label`), because the runner knows nothing of Hosts. It is not a **Label**, which is a GCP `key=value` marker.
_Avoid_: Prefix, tag

**Completion**:
The shell offering subcommands and flags when the user presses TAB. It offers nothing that depends on the config or the Cache, so Completion never causes a Sync.
_Avoid_: Autocomplete, suggestions

**Stale**:
A Scope whose data in the Cache is older than its staleness threshold, whose last Sync failed (a partial result counts as failed), or whose Source's fetch settings have changed since it was synced (docs/configuration.md lists them). The old Observations stay and show as Stale until a successful Sync replaces them.
_Avoid_: Expired, outdated

**Stale warning**:
The one line `hh` shows when any Scope is Stale: on stderr for a terminal, and in the Picker's Footer. It names the one most actionable Scope (a failed Sync, which includes a partial result, then one that is only old) with how long ago it failed or last succeeded and the cause, and counts the others. It is how a failed scheduled or background Sync reaches the user, who is told on their next run rather than when it fails. `warn_stale = false` turns it off.
_Avoid_: Alert, notification

**Due**:
A Scope a background Sync should fetch now: it is Stale and not within its retry backoff after a recent failure, or it has never been cached. A Scope that was never cached is Due but not Stale.
_Avoid_: Pending, expired

**Observation**:
One Source's record of a Host, tagged with its Source and Scope. Observations are the Cache's source of truth; Hosts are derived from them.
_Avoid_: Record, entry, row

**Template**:
A small expression the user writes in config to derive a value from one Source's response for one Host: its name, its Merge keys, or what its Source tile shows. `hh` has no built-in Templates: the user writes every one, and an entry missing a required Template is a config error. The Example config suggests a set.
_Avoid_: Mapping, formula, rule

**Merge key**:
A value a Source's Template derives for an Observation to say which Host it describes. Two Observations belong to one Host when they share any Merge key; an Observation may have several. A Merge key is not drawn as a Tile row, because the Host already carries the name and addresses it stands for, except that a tile draws a row for each Address (a Merge key that is an IP or a dotted name). The Example config's Merge keys link by IP address and by qualified name.
_Avoid_: Link, identity, join key

**Dropped Host**:
A Host that no Observation names, because every `host_name` Template rendered empty for its Observations. It is left out of every listing, and each Sync reports how many, naming the Source and Scope. An Exclusion is different: it drops Observations by name pattern during Sync.
_Avoid_: Hidden host, orphan

**Address**:
A place Connect can ssh to and the `addr` Built-in key matches: a Merge key that is an IP address or a dotted name. There is no separate source for Addresses, so any other Merge key links Observations but is never an Address. Each Address has a kind that follows from its value: `internal` (a private, loopback or link-local IP), `external` (any other IP) or `name` (a dotted name). A Source cannot declare a kind, so there is no `ansible_host` kind. When Connect has several Addresses of one kind it takes the one from the earliest Source in Source order. A Host with no Address is unaddressed.
_Avoid_: IP (an Address can be a name), endpoint, ssh target

**Label**:
A `key=value` marker on a GCP instance, as GCP's own API returns it. `hh` stores no Labels of its own: the Example config's GCP entry shows them as a Row group of rows, one `key=value` line each, and a Filter term matches one by its key and value like any other row.
_Avoid_: Tag

**Software inventory**:
A GCP instance's operating system and installed packages, as the OS Config agent on it reports them. The GCP Source fetches it with the instance and shows it in the same Source tile; it is not a Source of its own. Only the packages the user names are kept, so the Cache never holds a whole package list. An instance whose agent has not reported has none, and that is not an error.
_Avoid_: Inventory (the Ansible Source type), OS inventory, SBOM, Software

**Exclusion**:
A Source's list of name patterns. An Observation whose name matches one is dropped during Sync and never reaches the Cache. It applies to that Source only, so the Host can still appear through another Source's Observation.
_Avoid_: Filter, blacklist, ignore list

**Scope**:
The unit a Sync replaces or retains: one GCP project, one inventory file, one Chef server, or one Relbase server. Each Scope has its own status. A Scope is all or nothing: if a fetch fails or returns only part of the Scope (a GCP response that names zones it could not reach), the whole fetch counts as failed and the Cache keeps every Observation the Scope had before.
_Avoid_: Namespace, shard, partition, zone (GCP's name for a slice of a project)

**Example config**:
The configuration `hh example-config` prints: every Source type written out in full, with placeholder values, for the user to copy and edit. `hh` never applies it. It is a suggestion, not a default, so a config that leaves out a required Template does not inherit one from it.
_Avoid_: Default config, starter config, template config (a Template is one expression in it)

**Request fields**:
A Source's list of the parts of each API response it asks for, written as the `fields` key in config: instance fields for GCP (optional), node paths for Chef (required). A Template can only read what the list asks for; a path left out renders empty, with no error. Relbase and inventory have none, because their transports return a fixed shape. The path syntax and the Chef rules are in docs/configuration.md. It says what to fetch, not what to show (that is a Tile row).
_Avoid_: Select, projection, partial-search body

**Sample**:
The raw, unsanitized response that `hh sample` saved for a few Hosts of one Source entry, kept in the user's cache directory and used by `hh config check` to render Templates. It is not part of the Cache: clearing the Cache leaves Samples alone. It holds real names, addresses and labels, so it is never committed.
_Avoid_: Fixture, recording (both are sanitized and live in the repo), dump, snapshot

**Sync duration**:
How long a Scope's most recent fetch took, whether it succeeded or failed. It covers the Source fetch only, not writing to the Cache. A Scope that a Sync did not fetch keeps its previous Sync duration.
_Avoid_: Latency, elapsed time

**Setting**:
A named option in the config file's `[settings]` table, such as `stale_after` or `picker_layout`. A Setting has a built-in default.
_Avoid_: Option, preference, config key

**Override**:
A command-line flag value that replaces a Setting for one run. It beats the config file and the default, and it is never saved. A background Sync that a run starts keeps that run's Overrides.
_Avoid_: Flag option, env

## Picker UI

What the user sees in the interactive screen: the Query line with its Match count, the Host list, the Host detail (the Source tiles in a Tile flow, and an Overflow line if some tiles do not fit), then the Footer and the Key hints. The Host detail sits below the Host list or beside it, depending on the Layout. These terms name parts of the screen. They add no domain concepts: each renders one of the domain terms above.

**Picker**:
The full-screen interactive screen where the user searches for and chooses a Host.
_Avoid_: Selector, TUI, finder

**Query line**:
The single line at the top of the Picker where the user types, made of a prompt, the Query and the Caret. Its editing keys are in docs/ui.md.
_Avoid_: Text input, search box, prompt

**Query**:
The text the user has typed into the Query line. The Picker runs a Search with it on every edit.
_Avoid_: Search string, input

**Term**:
One whitespace-delimited piece of a Query. Every Term is either a Filter term or a Free term, and a Host must satisfy all of them; a Filter term with no value yet constrains nothing.
_Avoid_: Token, word, keyword

**Filter term**:
A Term that names a field and a value (`env:prod`, `policy_name:countercache`) and keeps only Hosts whose field holds that value. Its key is a Built-in key or else the key of a Tile row; how the separators and keys are read is in docs/usage.md. A Term with a field but no value yet (`env:`) constrains nothing. The value `*` alone matches any value of the field, so `env:*` keeps Hosts that have an `env` row; `env:*$` is the exact value `*`, for a row that holds a literal `*`.
_Avoid_: Filter (alone; it collides with Exclusion), facet

**Negation**:
A leading `!` on a Term (`!env:prod`, `!web`) that keeps only the Hosts the Term would not. It is whole-host: a Host is dropped if any of its Source tiles has a matching row, so every Host is in exactly one of a Filter term and its negation. A negated Free term matches by plain substring while a Free term also tolerates a near-miss, so a Host can satisfy both `wb1` and `!wb1`. `!env:*` finds Hosts with no `env` row at all, and `!source:gcp$` Hosts with no tile whose Source is `gcp`. A `!` with nothing after it constrains nothing, and Negation does not nest: a Term that starts `!!` constrains nothing and is reported. Not an Exclusion, which drops Observations during Sync.
_Avoid_: NOT filter, null filter, inverse

**Built-in key**:
A Filter term key that addresses a part of every Host rather than a Tile row: `name`, `source` or `addr` (`address` and `ip` are aliases of `addr`). It wins over a Tile row of the same label, which a Filter term then cannot reach, though it still draws and a Free term still finds it.
_Avoid_: Field

**Free term**:
A Term that names no field. It is matched against a Host's names, addresses and metadata, and a near-miss counts as a match only when no Host matches the Query without one.
_Avoid_: Fuzzy term, keyword

**Caret**:
The blinking block after the Query that marks where the next edit lands.
_Avoid_: Cursor, insertion point

**Match count**:
The "shown/total" figure under the Query line: how many Hosts match the Query.
_Avoid_: Result count, hit count

**Host list**:
The scrolling list of Hosts that match the Query, one FQDN per line.
_Avoid_: Host selector, results, matches

**Selection**:
The Host-list entry that is highlighted; the `picker_selection` setting picks how it is drawn (docs/ui.md). Moving it is _selecting_ a Host, one at a time or a page at a time (_paging_). Pressing Enter on it is _choosing_ that Host, which starts Connect. Selecting never connects.
_Avoid_: Selected host (as a noun for the entry), current item

**Layout**:
How the Picker places the Host detail relative to the Host list. The user chooses it in config: stacked, side-by-side, or auto, which picks side-by-side when the terminal is wide enough and stacked otherwise.
_Avoid_: View mode, orientation

**Stacked layout**:
The Layout with the Host detail below the Host list. It is also what a side-by-side Layout falls back to when the terminal is too narrow, frame by frame.
_Avoid_: Vertical layout, default layout

**Side-by-side layout**:
The Layout with the Host list on the left and the Host detail in a pane on the right.
_Avoid_: Split view, two-pane, horizontal layout

**Host detail**:
Everything, below or beside the Host list, that describes the Selection: the Source tiles, with an Overflow line if some do not fit, or the "no sources" line. The Selection row in the Host list is the Host's only caption, so the Host detail's first line is a tile's top border (or the "no sources" line).
_Avoid_: Details pane, metadata, preview

**Source tile**:
One bordered card for each Source that observed the Selection, showing the Tile rows its `tile` Template renders. Sources never override one another: each tile shows its own values as collected, and the Host takes from them only its names, aliases and addresses. A Host seen through several Scopes of the same Source has one tile per Scope. When the Selection has no Source, the Host detail shows a "no sources" line instead of tiles.
_Avoid_: Metadata tile, provenance tile, card, panel

**Tile flow**:
How the Host detail arranges Source tiles. The user chooses it in config: strips (the default), columns, or packed-columns. In columns and packed-columns every tile is drawn at exactly the width and height its content needs. Tiles are placed in Tile order, except that packed-columns lets a later, smaller tile drop into a gap under an earlier column.
_Avoid_: Tile layout (Layout is where the Host detail sits)

**Tile strip**:
One horizontal run of Source tiles side by side, in the strips Tile flow. Each tile is only as wide as its content needs, up to a cap, and tiles in a strip share one height. When the tiles do not all fit across, they continue in a further strip below.
_Avoid_: Tile row (that is a field inside a tile), tile line

**Tile column**:
One vertical stack of Source tiles with no gap rows between them, in the columns and packed-columns Tile flows. A column is as wide as its widest tile and narrower tiles are left-aligned in it. Columns sit side by side from the left.
_Avoid_: Tile strip (that is horizontal)

**Tile badge**:
The first line of a Source tile: the Source's type in capitals, tinted by type. A STALE mark follows it when the tile's Scope is Stale, and the tile's border turns grey.
_Avoid_: Tag, label, type chip

**Tile row**:
One label and its one or more values inside a Source tile, such as `os` and its value. The Source's `tile` Template renders each one (docs/configuration.md#the-tile-template); in code it is a `model.Row` with `Values`. A tile also draws one Tile row for each Address its Observation contributed, labelled with the Address's kind: the one place a Merge key is drawn. Tile rows stay with the Observation that carried them and are never merged into one value for the Host. A Filter term matches one by its label and any one of its values. Do not confuse it with an Observation.
_Avoid_: Attribute, line, entry, property, metadata

**Row group**:
Tile rows a Source tile draws together as a nested bordered block under a heading. The user starts one in the `tile` Template with a heading line (docs/configuration.md#the-tile-template). The block is only as wide as its widest line needs, left-aligned in the tile; it fills the tile's width only when a line has to wrap. The Example config shows GCP's Labels as one headed `labels` and Relbase's `db`, `tablet_type`, `keyrange` and `vttablet_port` as one group for each database, headed by its key.
_Avoid_: Labels group, Attribute group, sub-tile

**Highlight**:
Emphasis on the characters that matched the Query, in the Host list and the Source tiles. A Free term marks its match anywhere it is drawn; a Filter term marks the matched part of the value, only in a field its key applies to (never the key text, and nothing in a field the Picker does not draw, such as an alias). Bold and underlined unless the `picker_highlight` setting picks another static or an animated style.
_Avoid_: Match marking, bolding

**Highlight style**:
One of the looks the `picker_highlight` setting gives the Highlight. Every style is either a Static Highlight or an Animated Highlight; the docs and the Theme modal list the static ones first, then the animated ones, each group in alphabetical order. docs/ui.md lists them.
_Avoid_: Theme (the Theme modal changes more than this), colour scheme

**Static Highlight**:
A Highlight style whose look never changes: an underline, a colour or a gradient, chosen by the `picker_highlight` setting. The Picker draws it once and needs no redraw of its own.
_Avoid_: Plain highlight

**Animated Highlight**:
A Highlight style whose colours change over time, chosen by the `picker_highlight` setting. The Picker redraws it on its own, with no key press, so it costs more to show than a Static Highlight.
_Avoid_: Moving highlight

**Phase**:
One step of an Animated Highlight: the Picker shows the Highlight for the current Phase, and moving to the next Phase is what makes it look like motion. A Phase that is skipped or shown twice is a visible stutter.
_Avoid_: Frame (a frame is what the terminal draws, and one Phase can span several), tick

**Overflow line**:
A dim line that says some content did not fit: "+N more sources" under the tiles when there is no room for every Source tile, and "+N more fields" at the bottom of a tile whose rows are cut.
_Avoid_: Truncation notice, "more" line

**Footer**:
The warning line above the Key hints, such as the Stale warning. It is absent when there is nothing to warn about. docs/ui.md has how it reads during a Running Sync.
_Avoid_: Status bar, banner, warning bar

**Choice**:
A Filter term key or value the Picker offers for the Term at the Caret when the user presses Tab, with the number of Hosts that have it and are kept by the rest of the Query, every Term but the one being completed (`search.Completion` in code). A value Choice is exact: its Term ends in `$`, so it keeps the Hosts its count is of; the box draws the value without the `$`, which appears in the Query once the Choice is taken. A key Choice is a stepping stone: taking it reopens the box on that key's values, so its count says how many Hosts have the key (how many lack it, for a negated Term) but the Choice preview is not that list. `*` is never offered, it only matters when typed; a row holding a literal `*` is the value Choice `key:*$`, drawn with its `$`. Not the shell's Completion, which offers subcommands, flags and names.
_Avoid_: Suggestion, completion (the shell feature's name), autocomplete (as the noun; it is the `picker_autocomplete` setting name only)

**Empty Choice**:
A Choice that no Host kept by the rest of the Query has, so its count is 0. The `picker_empty_choices` setting shows it `dim` (faint, after the others; the default), `hide` (left out) or `keep` (like any other Choice).
_Avoid_: Zero Choice, dead Choice

**Completion box**:
The grid of Choices drawn under the Query line. Closed by Esc, a Caret move, or when nothing matches. Its size and paging are in docs/ui.md.
_Avoid_: Dropdown, popup

**Choice preview**:
The Host list, Highlight, Host detail and Match count drawn for the Query with the Completion box's selected Choice in place of the Term, while the box is open. A value Choice is exact, so the Host list is the one accepting it leaves. Not the Host detail, which describes the Selection.
_Avoid_: Live filter

**Theme modal**:
The box drawn over the Picker by Ctrl-T or F2, with a row for each Picker Setting. Moving a row's value changes the Picker behind it at once (the _preview_); Esc puts every value back, and Enter saves the changed Settings into the config file. docs/ui.md has the keys and what is saved.
_Avoid_: Settings screen, preferences, theme picker

**Help box**:
The box `?` (while the Query is empty) or F1 draws over the Picker, listing its keys in groups. Esc, Ctrl-C, F1, `?` or `q` closes it. The box's own title says "Keyboard shortcuts".
_Avoid_: Help screen, cheat sheet

**Unknown-key hint**:
The line `unknown filter key "x" (did you mean "y"?)` shown when a Filter term's key is neither a Built-in key nor the key of any Tile row in the Cache: on stderr for `hh search` and `hh <query>`, and on the Query line in the Picker. It names the nearest known key when one is close, and an empty Cache gives none.
_Avoid_: Typo warning, error

**Key hints**:
The last line of the Picker, listing the keys to choose a Host (Connect) and to cancel, and, over a non-empty Query, F3 and F4.
_Avoid_: Status bar, help line, shortcuts

**Performance Baseline**:
The committed record of what the Picker's frame, Search and Cache load cost, in allocations, bytes and time, and the memory a loaded Cache holds, as of main. A change that exceeds it by more than its margin is a performance regression, and the Baseline moves only when a change says so on purpose.
_Avoid_: Benchmark (a benchmark is one measurement; the Baseline is the agreed limits)
