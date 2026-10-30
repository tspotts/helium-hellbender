# helium-hellbender

A single-user CLI (the `hh` binary) that aggregates host and server metadata from several sources into a local cache, so a Linux sysadmin can search for a host and ssh to it without knowing its FQDN.

## Language

**Host**:
A server the admin can ssh to: the merge of every Observation that refers to the same machine, with a display name, aliases, addresses and metadata.
_Avoid_: Server, node, machine, system

**FQDN**:
A Host's fully qualified domain name, used as its display name when any Source knows one. A name from Chef, an inventory or Relbase outranks one a Source derives itself, such as GCP's internal DNS name. Connect prefers it over the Host's IP addresses.
_Avoid_: Hostname, display name

**Source**:
An external place that knows about hosts (GCP, Ansible inventory, Chef, Relbase). GCP is queried through Google's APIs directly, using credentials the user already has, with no `gcloud` run. Chef is queried through the Chef Server API directly, with no Chef tooling installed. Relbase is Etsy's registry of MySQL/Vitess database hosts.
_Avoid_: Provider, backend, inventory

**Sync**:
The explicit act of pulling hosts from every Source into the Cache.
_Avoid_: Refresh, import, update

**Running Sync**:
A Sync that is under way right now, whether the user ran `hh sync`, a run started one in the background, or a schedule did. The Picker shows that one is running and, when it ends, reloads the Hosts and Scope statuses it shows. It says nothing about which Scopes the Sync has fetched so far.
_Avoid_: In-flight sync, active sync

**Cache**:
The local store of Hosts that search reads. Search never queries a Source directly. It can be cleared, which removes everything in it; every Scope is then Due, so the next Sync refills it.
_Avoid_: Database, index, inventory

**Search**:
Finding Hosts in the Cache by matching a Query against names, addresses and metadata.
_Avoid_: Lookup, find

**Connect**:
Starting an ssh session to a chosen Host.
_Avoid_: Login, jump

**Completion**:
The shell offering subcommands and flags when the user presses TAB. It offers nothing that depends on the config or the Cache, so Completion never causes a Sync.
_Avoid_: Autocomplete, suggestions

**Stale**:
A Scope whose data in the Cache is older than its staleness threshold, whose last Sync failed or was partial, or whose Source's Exclusion, query (Chef and Relbase), chef_server_url (Chef) or url (Relbase) has changed since it was synced.
_Avoid_: Expired, outdated

**Stale warning**:
The one line `hh` shows when any Scope is Stale: on stderr for a terminal, and in the Picker's Footer. It names the one most actionable Scope (a failed Sync, then a partial one, then one that is only old) with how long ago it failed or last succeeded and the cause, and counts the others. It is how a failed scheduled or background Sync reaches the user, who is told on their next run rather than when it fails. `warn_stale = false` turns it off.
_Avoid_: Alert, notification

**Due**:
A Scope a background Sync should fetch now: it is Stale and not within its retry backoff after a recent failure, or it has never been cached. A Scope that was never cached is Due but not Stale.
_Avoid_: Pending, expired

**Observation**:
One Source's record of a Host, tagged with its Source and Scope. Observations are the Cache's source of truth; Hosts are derived from them.
_Avoid_: Record, entry, row

**Attribute**:
A name and one or more values a Source collected about a Host, such as an environment, an OS, an ansible user, an ansible group or the databases on a Relbase host. Attributes stay with the Observation that carried them; they are never merged into one value for the Host. A Filter term matches an Attribute by its name and any one of its values.
_Avoid_: Field, property, metadata

**Label**:
A `key=value` marker on a GCP instance, as GCP's own API returns it. Only the GCP Source has Labels: every other Source records the same kind of fact, even a set of them, as an Attribute with several values. A Filter term matches a Label by its key and value.
_Avoid_: Tag

**Exclusion**:
A Source's list of name patterns. An Observation whose name matches one is dropped during Sync and never reaches the Cache. It applies to that Source only, so the Host can still appear through another Source's Observation.
_Avoid_: Filter, blacklist, ignore list

**Scope**:
The unit a Sync replaces or retains as a whole: one GCP project, one inventory file, one Chef server, or one Relbase server. Each Scope has its own status.
_Avoid_: Partition, namespace, shard

**Sync duration**:
How long a Scope's most recent fetch took, whether it succeeded, partly succeeded or failed. It covers the Source fetch only, not writing to the Cache. A Scope that a Sync did not fetch keeps its previous Sync duration.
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
The single line at the top of the Picker where the user types, made of a prompt, the Query and the Caret.
Two definitions of "word" apply to editing it. Word moves (Alt-Left/Right, Alt-B/F) treat a word as a run of letters and digits (any script), skipping punctuation and spaces, so `env:prod` takes two steps. Delete word (Ctrl-W) deletes back to the start of the whitespace-delimited term, so one press removes a whole `env:prod` filter.
_Avoid_: Text input, search box, prompt

**Query**:
The text the user has typed into the Query line. The Picker runs a Search with it on every edit.
_Avoid_: Search string, input

**Term**:
One whitespace-delimited piece of a Query. Every Term is either a Filter term or a Free term, and a Host must satisfy all of them; a Filter term with no value yet constrains nothing.
_Avoid_: Token, word, keyword

**Filter term**:
A Term that names a field and a value (`env:prod`, `policy_name:countercache`) and keeps only Hosts whose field holds that value. Either `:` or `=` separates the field from the value, and the first one in the Term splits them. A Term with a field but no value yet (`env:`) constrains nothing. Its key is a Built-in key, or else an Attribute's or a Label's key.
_Avoid_: Filter (alone; it collides with Exclusion), facet

**Built-in key**:
A Filter term key that addresses a part of every Host rather than an Attribute or Label: `name`, `source` or `addr` (`address` and `ip` are aliases of `addr`). It wins over an Attribute or Label of the same name. Each is defined once, in one table, with how its values are read from a Host, whether it is enumerated (matches whole values) and which part of the screen it Highlights.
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
The Host-list entry that is highlighted, drawn with a marker at its left by default; the `picker_selection` setting picks another look (`marker`, `bar`, `focus`, `tint` or `arrows`). Moving it is _selecting_ a Host, one Host at a time or a page at a time (_paging_: the Selection jumps by the number of Host list rows on screen and stops at the first or last Host). Pressing Enter on it is _choosing_ that Host, which starts Connect. Selecting never connects.
_Avoid_: Selected host (as a noun for the entry), current item

**Layout**:
How the Picker places the Host detail relative to the Host list. The user chooses it in config: stacked, side-by-side, or auto, which picks side-by-side when the terminal is wide enough and stacked otherwise.
_Avoid_: View mode, orientation

**Stacked layout**:
The Layout with the Host detail below the Host list. It is also what a side-by-side Layout falls back to when the terminal is too narrow, frame by frame.
_Avoid_: Vertical layout, default layout

**Side-by-side layout**:
The Layout with the Host list on the left and the Host detail in a pane on the right, from about 100 columns up. The Host list then keeps the full height; the Source tiles flow within the right pane in the chosen Tile flow.
_Avoid_: Split view, two-pane, horizontal layout

**Host detail**:
Everything, below or beside the Host list, that describes the Selection: the Source tiles, with an Overflow line if some do not fit, or the "no sources" line. The Selection row in the Host list is the Host's only caption, so the Host detail's first line is a tile's top border (or the "no sources" line).
_Avoid_: Details pane, metadata, preview

**Source tile**:
One bordered card for each Source that observed the Selection, showing every Attribute that Source's Observation carries. Sources never override one another: each tile shows its own values as collected, and the Host takes from them only its names, aliases and addresses. A Host seen through several Scopes of the same Source has one tile per Scope. When the Selection has no Source, the Host detail shows a "no sources" line instead of tiles.
_Avoid_: Metadata tile, provenance tile, card, panel

**Tile flow**:
How the Host detail arranges Source tiles. The user chooses it in config: strips (the default), columns, or packed-columns. In columns and packed-columns every tile is drawn at exactly the width and height its content needs. Tiles are placed in the fixed tile order (inventory, chef, gcp, relbase, then Source name, Scope, name), except that packed-columns lets a later, smaller tile drop into a gap under an earlier column.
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
One field and its value inside a Source tile, such as `os` and its value, or an address kind and its address. A `name` address that only repeats the Observation's own name gets no Tile row: it is the Observation's name, which the Host already carries as its name or an alias, not an address worth a row. A Tile row is a part of the screen, not a record: do not confuse it with an Observation.
_Avoid_: Line, entry, property

**Labels group**:
A GCP tile's Labels, drawn as their own bordered block nested inside the tile below every Attribute, one line per Label, each drawn as an ordinary Tile row (the key, then the value, in the same colours). With the Attribute group, it is one of the two Tile rows that is not a single field and value.
_Avoid_: Sub-tile, tag list, labels row

**Attribute group**:
Attributes a Source type draws together as a nested bordered block under a heading, one line per value, each drawn as an ordinary Tile row (the key, then the value, in the same colours), instead of one Tile row for the key. Only a Relbase tile has one: `db`, `keyrange` and `tablet_type`, under the heading `database`. It looks like the Labels group but holds Attributes, not Labels, and a Filter term still matches each by its Attribute key.
_Avoid_: Labels group (that is GCP's), sub-tile

**Highlight**:
Emphasis on the characters that matched the Query, in the Host list and the Source tiles. A Free term marks its match anywhere it is drawn; a Filter term marks the matched part of the value, only in a field its key applies to (never the key text, and nothing in a field the Picker does not draw, such as an alias). Bold and underlined unless the `picker_highlight` setting picks a colour, gradient or animated style.
_Avoid_: Match marking, bolding

**Animated Highlight**:
A Highlight style whose colours change over time, chosen by the `picker_highlight` setting. The Picker redraws it on its own, with no key press, so it costs more to show than a static style.
_Avoid_: Moving highlight, shimmer (the code's name for its timer)

**Phase**:
One step of an Animated Highlight: the Picker shows the Highlight for the current Phase, and moving to the next Phase is what makes it look like motion. A Phase that is skipped or shown twice is a visible stutter.
_Avoid_: Frame (a frame is what the terminal draws, and one Phase can span several), tick

**Overflow line**:
A dim line that says some content did not fit: "+N more sources" under the tiles when there is no room for every Source tile, and "+N more fields" at the bottom of a tile whose rows are cut.
_Avoid_: Truncation notice, "more" line

**Footer**:
The warning line above the Key hints, such as the notice that cached data is Stale. While a Running Sync is under way the Stale notice ends with "(syncing)"; if that Sync fails, the notice comes back without it. It is absent when there is nothing to warn about.
_Avoid_: Status bar, banner, warning bar

**Choice**:
A Filter term key or value the Picker offers for the Term at the Caret when the user presses Tab, with the number of Hosts that have it and are kept by the rest of the Query, every Term but the one being completed (`search.Completion` in code). Not the shell's Completion, which offers subcommands, flags and names.
_Avoid_: Suggestion, completion (the shell feature's name), autocomplete (as the noun; it is the `picker_autocomplete` setting name only)

**Empty Choice**:
A Choice that no Host kept by the rest of the Query has, so its count is 0. The `picker_empty_choices` setting shows it `dim` (faint, after the others; the default), `hide` (left out) or `keep` (like any other Choice).
_Avoid_: Zero Choice, dead Choice

**Completion box**:
The grid of Choices drawn under the Query line, three columns of up to six rows, one page at a time. Closed by Esc, a Caret move, or when nothing matches.
_Avoid_: Dropdown, popup

**Choice preview**:
The Host list, Highlight, Host detail and Match count drawn for the Query with the Completion box's selected Choice in place of the Term, while the box is open. Not the Host detail, which describes the Selection.
_Avoid_: Live filter

**Theme modal**:
The box drawn over the Picker by Ctrl-T or F2, with a row for each of `picker_layout`, `picker_highlight`, `picker_selection`, `tile_flow`, `picker_empty_choices` and `picker_autocomplete`. Moving a row's value changes the Picker behind it at once (the _preview_); Esc puts every value back, and Enter saves into the config file the Settings that differ from when the modal opened, and only those, so a Setting a flag set for this run is not saved unless the user changed it in the modal.
_Avoid_: Settings screen, preferences, theme picker

**Key hints**:
The last line of the Picker, listing the keys to choose a Host (Connect) and to cancel.
_Avoid_: Status bar, help line, shortcuts

**Performance Baseline**:
The committed record of what the Picker's frame, Search and Cache load cost, in allocations, bytes and time, and the memory a loaded Cache holds, as of main. A change that exceeds it by more than its margin is a performance regression, and the Baseline moves only when a change says so on purpose.
_Avoid_: Benchmark (a benchmark is one measurement; the Baseline is the agreed limits)
