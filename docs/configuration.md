# Configuration

Back to the [README](../README.md).

- [Settings](#settings)
- [Sources](#source)
- [Excluding hosts](#excluding-hosts)
- [Narrowing a Chef Source](#narrowing-a-chef-source)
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
```

## `[settings]`

| Key | Default | Meaning |
| --- | --- | --- |
| `auto_sync` | `false` | When true, `hh` starts a detached background Sync whenever a Scope is due. |
| `stale_after` | `"12h"` | How old a Scope's data may get before it is Stale. |
| `retry_after` | `"1h"` | Backoff before retrying a Scope whose last Sync failed. |
| `warn_stale` | `true` | Warn on a terminal when cached data is Stale. |
| `address_preference` | unset | Order of `ansible_host`, `internal`, `external`, `name`. Unset means an FQDN first, then that order. |
| `probe_ssh_config` | `true` | Check your ssh config for a block for the host, and connect by plain name when one exists. |
| `picker_layout` | `"stacked"` | Picker Layout: `"stacked"` puts the Host detail below the Host list; `"side-by-side"` puts it in a pane to the right; `"auto"` is side by side when the terminal is at least 100 columns wide and stacked when narrower. See [ui.md](ui.md) and the [demo recording](assets/demos/picker_layout.gif). |
| `tile_flow` | `"strips"` | How the Host detail arranges Source tiles: `"strips"` draws Tile strips whose tiles share a height; `"columns"` draws every tile at the size it needs in Tile columns, filled in tile order; `"packed-columns"` does the same in columns of balanced height, a later small tile filling a gap under an earlier column. See [ui.md](ui.md#tile-flows) and the [recording of all three](assets/demos/tile_flow.gif). |
| `picker_highlight` | `"underline"` | How the Picker draws the Highlight: `"underline"` (bold and underlined, works without colour), `"amber"`, `"pill"`, `"orchid"`, `"cyan"`, the gradients `"sunset"`, `"aurora"`, `"ocean"` and `"ember"`, or the animated `"shimmer"`, `"rainbow"`, `"tide"`, `"borealis"`, `"lava"`, `"pulse"`, `"scanner"`, `"sparkle"`, `"matrix"`, `"fire"`, `"disco"`, `"heartbeat"`, `"glitch"`, `"neon"`, `"comet"`, `"frost"`, `"wave"`, `"plasma"`, `"lightning"`, `"candle"`, `"stardust"`, `"ripple"`, `"barber"`, `"marquee"`, `"synthwave"`, `"toxic"` `"gilded"` and `"cursor"`. See [ui.md](ui.md#highlight-styles). |
| `picker_autocomplete` | `true` | Tab in the Picker completes the Filter term at the Caret (see [ui.md](ui.md#completion-box)). When `false`, Tab does nothing. Must be a boolean. See the [demo](assets/demos/picker_autocomplete.gif). |
| `picker_empty_choices` | `"dim"` | How the Completion box shows an Empty Choice, one that no Host kept by the rest of the Query has. `"dim"`: faint, after the others. `"hide"`: left out; if every choice is empty the box does not open. `"keep"`: shown like any other choice. An unknown value is an error. See the [demo of all three values](assets/demos/picker_empty_choices.gif) and [ui.md](ui.md#completion-box). |

## `[[source]]`

Every Source takes `name` (required, unique), `type` (`inventory`, `gcp` or `chef`), an optional `stale_after` override and an optional `exclude_hosts`.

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

## Excluding hosts

Any `[[source]]` may set `exclude_hosts`, a list of regexes. During Sync, an Observation whose name matches one is dropped and never reaches the Cache.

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
- Editing the list, or a Chef Source's `query`, makes that Source's Scopes Stale, so the next background Sync (or `hh sync`) applies it.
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

## Files and environment

| What | Default | Override |
| --- | --- | --- |
| Config | `~/.config/hh/config.toml` | `--config`, `HH_CONFIG`, `XDG_CONFIG_HOME` |
| Cache (SQLite) | `~/.cache/hh/cache.db` | `XDG_CACHE_HOME` |
| Background sync log | `~/.local/state/hh/sync.log` | `XDG_STATE_HOME` |

The Cache is disposable. `hh clear-cache` deletes it and `hh sync` refills it. `HH_GCP_ENDPOINT` exists only in test builds; the shipped binary ignores it.

## Upgrading

The Cache layout changed when Sources stopped overriding one another. `hh` treats a Cache written by an older version as empty, so every Scope is Due and the first Sync after upgrading refetches everything. Remove `source_priority`, `environment_var`, `os_var`, `environment_labels` and `os_label` from your config first: unknown keys are an error, so a config that still sets them fails to load.

## How syncing works

`hh search` and the picker read only the Cache, never a Source. A Scope (one GCP project, one inventory file or one Chef server) is Stale when its data is older than `stale_after`, its last Sync failed or was partial, or its `exclude_hosts` or Chef `query` changed. With `auto_sync = true`, a detached background Sync refetches due Scopes while you work. Without it, run `hh sync` yourself. If a Sync is already running, `hh sync` waits for it.
