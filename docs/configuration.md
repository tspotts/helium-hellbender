# Configuration

Back to the [README](../README.md).

- [Settings](#settings)
- [Overriding a setting with a flag](#overriding-a-setting-with-a-flag)
- [Sources](#source)
- [Excluding hosts](#excluding-hosts)
- [Narrowing a Chef Source](#narrowing-a-chef-source)
- [Narrowing a Relbase Source](#narrowing-a-relbase-source)
- [Files and environment](#files-and-environment)
- [Upgrading](#upgrading)
- [How syncing works](#how-syncing-works)

## Config file

The config lives at `~/.config/hh/config.toml`. Override the location with `--config FILE` or `HH_CONFIG`; the flag wins. `XDG_CONFIG_HOME` is honoured. Unknown keys are an error. Durations are Go strings such as `"12h"`.

```toml
[settings]
auto_sync = true
stale_after = "12h"

[[source]]
name = "gcp"
type = "gcp"
projects = ["my-project"]

[[source]]
name = "chef"
type = "chef"
query = "chef_environment:prod"
exclude_hosts = ["^test-"]

[[source]]
name = "ansible"
type = "inventory"
paths = ["~/ansible/inventories/*.ini"]

[[source]]
name = "relbase"
type = "relbase"
url = "https://relbase.example.com/mysqld"
query = "db_class=etsy_certs"
```

## `[settings]`

| Key | Default | Meaning |
| --- | --- | --- |
| `auto_sync` | `false` | When true, `hh` starts a detached background Sync whenever a Scope is due. |
| `stale_after` | `"12h"` | How old a Scope's data may get before it is Stale. |
| `retry_after` | `"1h"` | Backoff before retrying a Scope whose last Sync failed. |
| `warn_stale` | `true` | Warn on a terminal when cached data is Stale. See the [demo](assets/demos/stale_warning.gif). |
| `address_preference` | unset | Order of `ansible_host`, `internal`, `external`, `name`. Unset means an FQDN first, then that order. See the [demo](assets/demos/address_preference.gif). |
| `probe_ssh_config` | `true` | Check your ssh config for a block for the host, and connect by plain name when one exists. |
| `picker_layout` | `"stacked"` | Picker Layout: `"stacked"` puts the Host detail below the Host list; `"side-by-side"` puts it in a pane to the right; `"auto"` is side by side when the terminal is at least 100 columns wide and stacked when narrower. See [ui.md](ui.md) for the three values side by side: [stacked](assets/demos/picker_layout_stacked.gif), [side-by-side](assets/demos/picker_layout_side-by-side.gif) and [auto](assets/demos/picker_layout_auto.gif). |
| `tile_flow` | `"strips"` | How the Host detail arranges Source tiles: `"strips"` draws Tile strips whose tiles share a height; `"columns"` draws every tile at the size it needs in Tile columns, filled in tile order; `"packed-columns"` does the same in columns of balanced height, a later small tile filling a gap under an earlier column. See [ui.md](ui.md#tile-flows) for the three side by side: [strips](assets/demos/tile_flow_strips.gif), [columns](assets/demos/tile_flow_columns.gif) and [packed-columns](assets/demos/tile_flow_packed-columns.gif). |
| `picker_highlight` | `"underline"` | How the Picker draws the Highlight: `"underline"` (bold and underlined, works without colour), `"amber"`, `"pill"`, `"orchid"`, `"cyan"`, the gradients `"sunset"`, `"aurora"`, `"ocean"` and `"ember"`, or the animated `"shimmer"`, `"rainbow"`, `"tide"`, `"borealis"`, `"lava"`, `"pulse"`, `"scanner"`, `"sparkle"`, `"matrix"`, `"fire"`, `"disco"`, `"heartbeat"`, `"glitch"`, `"neon"`, `"comet"`, `"frost"`, `"wave"`, `"plasma"`, `"lightning"`, `"candle"`, `"stardust"`, `"ripple"`, `"barber"`, `"marquee"`, `"synthwave"`, `"toxic"` `"gilded"`, `"cursor"`, `"shuriken"`, `"spinline"`, `"blackhole"` and `"fade"`. See [ui.md](ui.md#highlight-styles). |
| `picker_autocomplete` | `true` | Tab in the Picker completes the Filter term at the Caret (see [ui.md](ui.md#completion-box)). When `false`, Tab does nothing. Must be a boolean. See the [demo](assets/demos/picker_autocomplete.gif). |
| `picker_empty_choices` | `"dim"` | How the Completion box shows an Empty Choice, one that no Host kept by the rest of the Query has. `"dim"`: faint, after the others. `"hide"`: left out; if every choice is empty the box does not open. `"keep"`: shown like any other choice. An unknown value is an error. See [ui.md](ui.md#completion-box) for the three side by side: [dim](assets/demos/picker_empty_choices_dim.gif), [hide](assets/demos/picker_empty_choices_hide.gif) and [keep](assets/demos/picker_empty_choices_keep.gif). |

## Overriding a setting with a flag

Every `[settings]` key has a flag of the same name in kebab-case that replaces the config file's value for one run, so you can use `hh` in another environment without editing the file. A flag is global: put it before or after the command (`hh --picker-layout side-by-side`, `hh sync --stale-after 1h`). A flag the command does not use is accepted and ignored. The [demo](assets/demos/flag_overrides.gif) runs `hh` with two or three flags over a config file that holds only Sources, and the [stale warning demo](assets/demos/stale_warning.gif) uses `--stale-after=1s` and `--no-warn-stale`.

```sh
hh --picker-layout side-by-side --picker-highlight sunset
hh sync --stale-after 1h
hh --no-warn-stale search web
```

- The flag beats the config file, which beats the default. Nothing is written to the config or the Cache, and the next run without the flag is back to the file.
- A bool takes `--key` and `--no-key` (`--auto-sync`, `--no-warn-stale`), never `--key=false`.
- Any other flag takes `--key VALUE` or `--key=VALUE`. A duration is a Go string such as `1h`; `--address-preference` takes a comma-separated list such as `internal,name`; an empty one (`--address-preference=`) restores the default order.
- A bad value is a usage error (exit 2) with the same message the config file gives for that key.
- `--stale-after` replaces the global `stale_after` only. A Source that sets its own `stale_after` keeps it.
- When `auto_sync` starts a background Sync, that Sync gets the same flags as the run that started it.
- `[[source]]` keys have no flags: change them in the file or point `--config` at another file.

## `[[source]]`

Every Source takes `name` (required, unique), `type` (`inventory`, `gcp`, `chef` or `relbase`), an optional `stale_after` override and an optional `exclude_hosts`. A key that belongs to another type is a config error: `source "inv": url not valid for type "inventory"`.

**`inventory`** reads Ansible INI files. `ansible_host`, group vars and children are honoured. Every host var is an Attribute, `ansible_user` and `ansible_port` included; `host:port` entries are reported as `ansible_port`.

| Key | Meaning |
| --- | --- |
| `paths` | Required. List of file globs; `~` is expanded. |

**`gcp`** lists Compute instances. Set at least one of `projects`, `folders` or `organizations`; folders and organizations are walked recursively.

| Key | Meaning |
| --- | --- |
| `projects`, `folders`, `organizations` | Where to look. |
| `include`, `exclude` | Globs on project IDs. `exclude` applies after `include`. |
| `quota_project` | Project to bill API calls to. |
| `workers` | Parallel fetches. Default 8. |

**`chef`** runs `knife search node`. Every key is optional.

| Key | Meaning |
| --- | --- |
| `query` | Chef search query. Default `*:*`. See [Narrowing a Chef Source](#narrowing-a-chef-source). |
| `profile` | Passed to knife as `--profile`. |
| `config` | Passed to knife as `--config`. |
| `knife` | The knife binary. Default `knife`. |

**`relbase`** reads Relbase's `/mysqld` endpoint (Relbase is Etsy's registry of MySQL/Vitess database hosts) with one anonymous GET per Sync: no tool, no credentials, a 30-second timeout. One Source is one Scope, named after the Source.

| Key | Meaning |
| --- | --- |
| `url` | Required. The complete `/mysqld` endpoint: an absolute `http` or `https` URL whose path ends in `/mysqld`, such as `https://relbase.example.com/mysqld`. A base URL, another endpoint or a trailing slash is a config error that names the `.../mysqld` form. The path rule ignores a query string, so a URL with its own query string works when `query` is unset. |
| `query` | Optional. A plain query string, without the leading `?`, appended to `url`: `db_class=etsy_certs&side=A`. See [Narrowing a Relbase Source](#narrowing-a-relbase-source). |

Every row becomes a Host named by its `host` FQDN, with that name as its one address (`hh` resolves no IPs). Disabled rows are included, with `enabled` as an Attribute, so `enabled:true` keeps the live ones; the A and B sides of a database are separate Hosts. The Attributes are `enabled`, `side`, `db_class`, `dataset`, `zone` and `is_vitess_native`. The Labels are `db=<database>`, `keyrange=<range>` and `tablet_type=<type>`, one per database and tablet on the host; a row with no `vitess` entry has only its `db` Labels. The rest of the row (`mysql_role`, `db_number`, `port`, `vitess_tablet_types`, which the `tablet_type` Labels already carry, monitoring counters, read-only flags, freshness dates and so on) is dropped. A host that GCP or Chef also reports under the same FQDN is one Host, named by that FQDN, with a tile per Source.

Failure is all-or-nothing: an answer that is not HTTP 2xx, has a `status` other than `success`, cannot be parsed, or does not arrive within the timeout fails the Scope, keeps the Hosts from the last good Sync and marks the Scope Stale (`hh sources` shows the error). A `success` answer is authoritative: a host that left Relbase is gone at the next Sync, and one with no rows empties the Scope. `hh sync` reports `relbase: ok (1 scopes, 40 hosts)`, with `, N excluded` when `exclude_hosts` dropped rows.

## Excluding hosts

Any `[[source]]` may set `exclude_hosts`, a list of regexes. During Sync, an Observation whose name matches one is dropped and never reaches the Cache. `hh sync` counts the drops: `chef: ok (1 scopes, 28 hosts, 2 excluded)`. The [demo](assets/demos/exclude_hosts.gif) excludes the stage web Hosts from a Chef Source: `hh sync` reports `2 excluded`, and `hh search web-04` then finds it only in the inventory.

```toml
[[source]]
name = "chef"
type = "chef"
exclude_hosts = ["^test-", '\.sandbox\.']
```

- Patterns are [RE2](https://github.com/google/re2/wiki/Syntax), unanchored and case-insensitive: `foo` matches anywhere in the name; add `^` or `$` to anchor. An invalid pattern is a config error.
- The pattern is matched against the name that Source reports for the host, not the merged Host's FQDN. An inventory file may list short names.
- The list applies to its own Source only. A host excluded from Chef still appears if another Source reports it; to hide it everywhere, add the pattern to each Source.
- `hh sync` reports the number dropped: `chef: ok (3 scopes, 120 hosts, 4 excluded)`.
- Editing the list, a Chef or Relbase Source's `query`, or a Relbase Source's `url`, makes that Source's Scopes Stale, so the next background Sync (or `hh sync`) applies it.
- This is separate from a `gcp` Source's `exclude`, which takes globs on project IDs.

## Narrowing a Chef Source

`exclude_hosts` drops nodes after `knife` has fetched them all. To fetch fewer, set `query` on a Chef Source: a [Chef search](https://docs.chef.io/infra_language/search/) query, default `*:*`, passed to `knife search node`. The Chef server evaluates it, so a narrow query also makes Sync faster.

```toml
[[source]]
name = "chef"
type = "chef"
query = "name:*.etsy-mysql-* OR name:*.etsy-redis-*"
```

- Chef search is Lucene syntax, not regex: `*` and `?` wildcards (a leading `*` is allowed), `AND`, `OR`, `NOT`, and parentheses.
- Match on `name:`, the node name, which is the FQDN on GCP nodes. `fqdn:` can match nothing on nodes that report no `fqdn` attribute (seen on policyfile nodes).
- Other useful fields: `chef_environment:prod`, `role:web`.
- Surrounding whitespace is ignored, so a TOML multi-line string (`query = """` ... `"""`) works. Chef itself rejects it, so `hh` trims it.
- Test a query before syncing: `knife search node '<query>' -i` prints how many nodes match.
- `query` and `exclude_hosts` combine: the query picks what is fetched, then `exclude_hosts` drops from that.

## Narrowing a Relbase Source

`exclude_hosts` drops rows after Relbase has returned them all. To fetch fewer, set `query` on a Relbase Source: a plain query string, as a browser shows it after the `?`. `hh` appends it to `url` with a `?` and sends it verbatim. Relbase evaluates it, so a narrow query also makes Sync faster and smaller.

```toml
[[source]]
name = "relbase"
type = "relbase"
url = "https://relbase.example.com/mysqld"
query = "db_class=etsy_certs&side=A"
```

- Write it without a leading `?`. Nothing is encoded or reordered, so encode any character that needs it yourself.
- Narrowing has one place. A `url` that already carries a query string (a pasted browser URL such as `https://relbase.example.com/mysqld?db_class=etsy_certs`) works when `query` is unset and is sent unchanged. Setting both is a config error: `url "..." already has a query string; set query or put it in url, not both`.
- Surrounding whitespace is ignored, so a TOML multi-line string (`query = """` ... `"""`) works. An empty `query` narrows nothing.
- Relbase ignores a parameter name it does not know, so a misspelled parameter returns every row. `hh` does not warn about it.
- A repeated parameter keeps only its last value (`side=A&side=B` means `side=B`), so there is no OR across values in one Source. For that, configure a second `relbase` Source with its own `query`; a host both return is one Host with a tile per Source.
- A query that matches no row is a success with no rows, so it empties the Source: `hh sync` reports `relbase: ok (1 scopes, 0 hosts)` and no warning is given. Check a query first: `curl -s 'https://relbase.example.com/mysqld?db_class=etsy_certs&side=A'` shows the rows it would fetch.
- `query` and `exclude_hosts` combine: the query picks what is fetched, then `exclude_hosts` drops from that.

## Files and environment

| What | Default | Override |
| --- | --- | --- |
| Config | `~/.config/hh/config.toml` | `--config`, `HH_CONFIG`, `XDG_CONFIG_HOME` |
| Cache (SQLite) | `~/.cache/hh/cache.db` | `XDG_CACHE_HOME` |
| Background sync log | `~/.local/state/hh/sync.log` | `XDG_STATE_HOME` |

The Cache is disposable. `hh clear-cache` deletes it and `hh sync` refills it. `HH_GCP_ENDPOINT` exists only in test builds; the shipped binary ignores it.

## Upgrading

The Cache layout changed when Sources stopped overriding one another. `hh` treats a Cache written by an older version as empty, so every Scope is Due and the first Sync after upgrading refetches everything. Remove `source_priority`, `environment_var`, `os_var`, `environment_labels` and `os_label` from your config first: unknown keys are an error, so a config that still sets them fails to load.

Merging by FQDN (so that a Relbase row and the GCP instance of that name are one Host) changed the layout again. This time the merged Hosts are rebuilt from the cached Observations the first time `hh` reads the Cache; no Sync is needed.

## How syncing works

`hh search` and the picker read only the Cache, never a Source. A Scope (one GCP project, one inventory file, one Chef server or one Relbase server) is Stale when its data is older than `stale_after`, its last Sync failed or was partial, or its `exclude_hosts`, its Chef or Relbase `query`, or its Relbase `url` changed. With `auto_sync = true`, a detached background Sync refetches due Scopes while you work. Without it, run `hh sync` yourself. If a Sync is already running, `hh sync` waits for it.
