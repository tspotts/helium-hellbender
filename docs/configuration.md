# Configuration

Back to the [README](../README.md).

- [Config file](#config-file)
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

The config lives at `~/.config/hh/config.toml`. `hh example-config` prints a sample with every setting and Source key, commented out, to start from (the file is [`internal/config/config.example.toml`](../internal/config/config.example.toml)). The first time `hh` runs with no file at the default location, it writes that sample there (and the directory, if needed), says so on stderr, and carries on with it; its one Source reads `~/inventory/*.ini`, so edit it to point at your Sources. A file that is already there is never replaced. Override the location with `--config FILE` or `HH_CONFIG`; the flag wins. A path named that way is never created: if the file is missing, `hh` says so and exits 1. `XDG_CONFIG_HOME` is honoured. Unknown keys are an error. Durations are Go strings such as `"12h"`.

```toml
[settings]
auto_sync = true
stale_after = "12h"

[[source]]
name = "gcp"
type = "gcp"
projects = ["my-project"]
fields = ["id", "name", "zone", "machineType", "labels", "networkInterfaces(networkIP,accessConfigs/natIP)"]
host_name = '{{ .name }}.{{ .zone | basename }}.c.{{ .zone | project_of }}.internal'
keys = [
'''{{ range .networkInterfaces }}{{ .networkIP }}
{{ range .accessConfigs }}{{ .natIP }}
{{ end }}{{ end }}''',
'{{ qualified host_name }}',
]
tile = '''
instance_id={{ .id }}
machine_type={{ .machineType | basename }}
project={{ .zone | project_of }}
zone={{ .zone | basename }}
[labels]
{{ range $k, $v := .labels }}{{ $k }}={{ $v }}
{{ end }}'''

[[source]]
name = "chef"
type = "chef"
query = "chef_environment:prod"
exclude_hosts = ["^test-"]

[[source]]
name = "ansible"
type = "inventory"
paths = ["~/ansible/inventories/*.ini"]
host_name = '{{ .name }}'
keys = ['{{ qualified .vars.ansible_host }}', '{{ qualified host_name }}']
tile = '''
{{ range .groups | sort }}group={{ . }}
{{ end }}{{ range sort (keys .vars) }}{{ . }}={{ index $.vars . }}
{{ end }}'''

[[source]]
name = "relbase"
type = "relbase"
url = "https://relbase.example.com/mysqld"
query = "db_class=acme_carts"
host_name = '{{ .host }}'
keys = ['{{ qualified .host }}']
tile = '''
side={{ .side }}
# ... the rest of the Example config's relbase lines (hh example-config)
'''
```

### The `tile` Template

Every `[[source]]` entry writes one `tile` Template, the text of its Source tile in the Host detail. It may be empty (`tile = ""`) and is required. It renders to text, one line for each row, and `hh` reads that text line by line:

- Each line is trimmed and blank lines are dropped. A line splits at its first `=` into a label and a value, both trimmed. A line with no `=`, an empty label or an empty value gives no row, so a value that is missing for a Host shows no row.
- The same label on several lines is one row with several values, in order. Write a list one value to a line: `{{ range .tags }}tag={{ . }}` followed by a newline and `{{ end }}`. A list printed on its own lines puts every value after the first on a line with no `=`, which is dropped.
- A line `[heading]` with no `=` starts a Row group: every row after it is drawn in one box under that heading, until the next heading. A heading with no rows is left out.
- A rendered value is read as text, so a value that itself contains a newline starts a new line, and `=` inside a value stays in the value only up to the line it is on. A value such as `[prod]` alone on its line reads as a heading. Keep values on the line that labels them; `hh config check` against a Sample shows what a Host renders.
- To turn a table into one row for each key, range over it: `{{ range $k, $v := .labels }}{{ $k }}={{ $v }}` and a newline.

[Templates](templates.md) documents the functions and syntax a `tile`, `host_name` or `keys` Template can use, with an example for each.

A Sync warns once for a Scope only when `tile` renders no row for every Host. `hh config check` also lists each label that is empty for every sampled Host as a hint; a hint does not fail the run. The old `[[source.row]]` tables, with their `label`, `value`, `group` and `optional` keys, are gone: an entry that still has them fails to load.

## `[settings]`

The six Picker keys `tile_flow`, `picker_layout`, `picker_selection`, `picker_highlight`, `picker_autocomplete` and `picker_empty_choices` can also be tried and saved from inside the Picker, with no file editing: Ctrl-T or F2 opens the [Theme modal](ui.md#theme-modal).

| Key | Default | Meaning |
| --- | --- | --- |
| `auto_sync` | `false` | When true, `hh` starts a detached background Sync whenever a Scope is due. |
| `stale_after` | `"12h"` | How old a Scope's data may get before it is Stale. |
| `retry_after` | `"1h"` | Backoff before retrying a Scope whose last Sync failed. |
| `warn_stale` | `true` | Warn on a terminal when cached data is Stale. See the [demo](assets/demos/stale_warning.gif). |
| `address_preference` | unset | Order of `internal`, `external`, `name`. `ansible_host` is a load error. Unset means an FQDN first, then that order. See the [demo](assets/demos/address_preference.gif). |
| `probe_ssh_config` | `true` | Check your ssh config for a block for the host, and connect by plain name when one exists. |
| `exec_confirm` | `true` | `hh exec` shows the Remote command and the Hosts and asks `Run on N Hosts? [y/N]` before it runs anything. When `false`, it never asks. `--yes` skips the question for one run, and `--dry-run` never asks. With stdin or stderr not a terminal and no `--yes`, `exec` refuses to run (a usage error) unless this is `false`. Must be a boolean. The flags are `--exec-confirm` and `--no-exec-confirm`. See [Asking first](usage.md#asking-first). |
| `tile_flow` | `"strips"` | How the Host detail arranges Source tiles: `"strips"` draws Tile strips whose tiles share a height; `"columns"` draws every tile at the size it needs in Tile columns, filled in tile order; `"packed-columns"` does the same in columns of balanced height, a later small tile filling a gap under an earlier column. See [ui.md](ui.md#tile-flows) for the three side by side: [strips](assets/demos/tile_flow_strips.gif), [columns](assets/demos/tile_flow_columns.gif) and [packed-columns](assets/demos/tile_flow_packed-columns.gif). |
| `picker_layout` | `"stacked"` | Picker Layout: `"stacked"` puts the Host detail below the Host list; `"side-by-side"` puts it in a pane to the right; `"auto"` is side by side when the terminal is at least 100 columns wide and stacked when narrower. See [ui.md](ui.md) for the three values side by side: [stacked](assets/demos/picker_layout_stacked.gif), [side-by-side](assets/demos/picker_layout_side-by-side.gif) and [auto](assets/demos/picker_layout_auto.gif). |
| `picker_selection` | `"marker"` | How the Host list draws the Selection: `"marker"` is a `▌` at the left of the row; `"bar"` fills the row with the accent colour; `"focus"` marks the row with `❯`, makes it bold and dims the others; `"tint"` tints the row and shows `⏎ connect` at its right; `"arrows"` tints the row between `▶` and `◀` and names the Host in the Key hints. An unknown value is an error. See [ui.md](ui.md#selection-styles) for the five values side by side: [marker](assets/demos/picker_selection_marker.gif), [bar](assets/demos/picker_selection_bar.gif), [focus](assets/demos/picker_selection_focus.gif), [tint](assets/demos/picker_selection_tint.gif) and [arrows](assets/demos/picker_selection_arrows.gif). |
| `picker_highlight` | `"underline"` | How the Picker draws the Highlight. Static styles: `"amber"`, `"aurora"`, `"cyan"`, `"ember"`, `"ocean"`, `"orchid"`, `"pill"`, `"sunset"` or `"underline"` (bold and underlined, works without colour). Animated styles: `"barber"`, `"binarypath"`, `"blackhole"`, `"borealis"`, `"candle"`, `"comet"`, `"crt"`, `"cursor"`, `"decrypt"`, `"disco"`, `"drip"`, `"fade"`, `"fire"`, `"frost"`, `"gilded"`, `"glitch"`, `"heartbeat"`, `"lava"`, `"lightning"`, `"marquee"`, `"matrix"`, `"melt"`, `"neon"`, `"pacman"`, `"plasma"`, `"pulse"`, `"radar"`, `"rainbow"`, `"ripple"`, `"scanner"`, `"shimmer"`, `"shuriken"`, `"sparkle"`, `"spinline"`, `"stardust"`, `"sweep"`, `"synthwave"`, `"tide"`, `"toxic"`, `"unstable"`, `"vhstape"` or `"wave"`. See [ui.md](ui.md#highlight-styles). |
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

**`inventory`** reads Ansible INI files. Group vars and children are honoured. Each host is handed to the Source's Templates as `{name, vars, groups, port}`, where `vars` has the group vars applied and a `host:port` entry as `ansible_port`. The entry must write `host_name`, `keys` and `tile`; `hh example-config` prints a working set, and the comments there are the reference. There are no built-in defaults.

| Key | Meaning |
| --- | --- |
| `paths` | Required. List of file globs; `~` is expanded. |

**`gcp`** lists Compute instances. A GCP instance has no project field, so a Template reads the project from a resource URL with `project_of` (`{{ .zone | project_of }}`). Design notes and the original spec called this function `project_of_zone`; the shipped name is `project_of`. Set at least one of `projects`, `folders` or `organizations`; folders and organizations are walked recursively.

| Key | Meaning |
| --- | --- |
| `projects`, `folders`, `organizations` | Where to look. |
| `include`, `exclude` | Globs on project IDs. `exclude` applies after `include`. |
| `quota_project` | Project to bill API calls to. |
| `workers` | How many projects are fetched at once. Default 8. |
| `fields` | Optional. A list of Compute instance fields to ask for, such as `["id", "name", "zone", "labels", "networkInterfaces(networkIP)"]`; a Template can read only what it lists. Leave it out to fetch whole instances. |
| `inventory_packages` | Optional. A list of package-name globs, such as `["mysql*", "percona*", "openssl"]`. Setting it turns on the Software inventory (below); leaving it out means `hh` never calls OS Config. |
| `host_name`, `keys`, `tile` | Templates: the instance's name, its Merge keys and the text of its tile. `host_name`, `keys` and `tile` are all required (`keys` and `tile` may be empty). `hh example-config gcp` has a full entry. |

**Software inventory.** A GCP instance's operating system and installed packages, as the OS Config agent on it reports them (the data behind `gcloud compute os-config inventories describe`). With `inventory_packages` set, each Sync also lists OS Config's inventories, one call per zone that holds instances, and hands each instance's to the Templates as `.inventory`:

- `.inventory.os` has `long_name`, `short_name`, `version`, `kernel_release` and `osconfig_agent_version`.
- `.inventory.packages` maps a package name to its installed version, holding only the names that match a glob. A full inventory is hundreds of KB per instance, so nothing else is kept in the Cache.
- `.inventory.updated` is when the agent last reported (RFC 3339), which can be days old on an instance whose agent has stopped. A Scope is still Stale only when `hh`'s own Sync is old.

An instance whose agent has not reported has no `.inventory`, and a tile written with `{{ with .inventory }}` shows no rows for it. `hh` adds `id` and `zone` to `fields` itself when you set `inventory_packages`. The Example config's tile draws a `Software` group with `inventory_updated`, `os` and one row per package, so `hh search mysql-server:8.0.36` finds the instances running that version.

A project whose OS Config API is off, or where you lack the `roles/osconfig.inventoryViewer` role, answers 403 or 404. The Scope still syncs, without Software rows, and Sync warns once naming the project. Any other OS Config failure fails the whole Scope and keeps its cached Hosts, as for a Compute failure (see [ADR 0016](adr/0016-software-inventory-rides-the-gcp-source.md)).

**GCP credentials.** `hh` calls the Google APIs itself and never runs `gcloud`. It uses your Application Default Credentials, found in this order: the file named by `GOOGLE_APPLICATION_CREDENTIALS`, then `~/.config/gcloud/application_default_credentials.json` (the file `gcloud auth application-default login` writes; `CLOUDSDK_CONFIG` moves its directory). Two credential types are supported: `authorized_user` (a `gcloud` login) and `service_account` (a key file). Any other type, such as workload identity federation, is rejected with an error naming it. `hh` asks Google for one access token per run, keeps it in memory, and never writes to the credentials file. If the API rejects the token, it asks once more, then gives up. A revoked or expired login fails the Scope, keeps the cached Hosts and marks the Scope Stale; run `gcloud auth application-default login` again.

`hh` reads only the environment variables `GOOGLE_APPLICATION_CREDENTIALS` and `CLOUDSDK_CONFIG` for GCP.

**`chef`** queries the Chef Server API itself (a signed partial search over HTTPS): no tool needs to be installed, but Chef credentials are required to authenticate API requests. `hh` signs requests using your RSA private key and sends them directly to the Chef Server. Every key is optional when a `~/.chef/credentials` profile supplies the credentials.

**Getting Chef credentials at Etsy:** Follow the instructions at [Using knife](https://docs.example.com/chef-docs/how-tos/using-knife/) to obtain your Chef credentials (`.pem` key from 1Password and configuration details). You'll need these to authenticate with the Chef Server.

| Key | Meaning |
| --- | --- |
| `client_name` | The Chef client (or user) name to sign requests as. |
| `client_key` | Path to the client's RSA private key (PEM). `~` is expanded; a relative path is relative to `~/.chef` (or `CHEF_HOME`). |
| `chef_server_url` | The server URL including the organization, such as `https://chef.example.com/organizations/acme`. Must be `https://`. |
| `profile` | A profile in `~/.chef/credentials` to read the three values above from. |
| `ssl_ca_file` | A PEM file of CA certificates to trust, in addition to the system roots. |
| `query` | Chef search query. Default `*:*`. See [Narrowing a Chef Source](#narrowing-a-chef-source). |
| `host_name`, `keys`, `tile` | Templates: the node's name, its Merge keys and the text of its tile. Required (`keys` and `tile` may be empty). `hh example-config` has a full entry. |
| `fields` | Required. A list of paths into the node as Chef merges its attribute layers, such as `["name", "fqdn", "gce.instance.zone"]`; the search asks for exactly these. A path is a string split on `.`. A Template reads it by its name with each `.` written `_`: `"gce.instance.zone"` is `.gce_instance_zone`. That name must be a plain identifier and no two paths may give the same one. A key that itself contains a `.` cannot be reached. Only `null` and the server's `ERROR - Attribute does not exist` are missing; a number, list or hash reaches the Template whole (numbers keep their written digits, see [Templates](templates.md)). A path addresses the merged node, with no attribute layer in front. |

**Explicit mode.** Setting any of `client_name`, `client_key` or `chef_server_url` requires all three, and the credentials file is never read. Combining `profile` with any of them is a config error.

**Profile mode.** With none of those three set, `hh` reads the profile from `~/.chef/credentials` (a TOML file with one table per profile; the client name is read from `client_name`, or `node_name` if `client_name` is absent (Chef RFC 099 prefers `client_name`); other keys in the profile are ignored). The profile is chosen by, in order: the `profile` key, the `CHEF_PROFILE` environment variable, the name in `~/.chef/context`, then `default`. A missing `default` profile is ignored, so the error names the keys that are unset; any other missing profile is an error. `CHEF_HOME` moves the `~/.chef` directory and `CHEF_CREDENTIALS_FILE` names the credentials file directly.

Client key: the file must be an unencrypted RSA private key (PKCS#1 or PKCS#8); an encrypted key is not supported. Errors name the key file by path and never print key material, and nothing secret is written to the Cache or the logs.

TLS is always verified; there is no switch to turn it off, and no client certificate is sent. `hh` trusts the system roots plus `SSL_CERT_FILE` (if set) plus one more source: the Source's `ssl_ca_file`, else the profile's `ssl_ca_file` or `ssl_ca_path`, else the PEM files in `~/.chef/trusted_certs`. A profile that sets `ssl_verify_mode :verify_none` is rejected with an error; set `ssl_ca_file` to trust a private CA instead.

`hh` reads only the environment variables `CHEF_PROFILE`, `CHEF_HOME`, `CHEF_CREDENTIALS_FILE` and `SSL_CERT_FILE`.

```toml
[[source]]
name = "chef"
type = "chef"
client_name = "hh-readonly"
client_key = "~/.chef/hh-readonly.pem"
chef_server_url = "https://chef.example.com/organizations/acme"
ssl_ca_file = "~/.chef/corp-ca.pem"
```

One Source is one Scope, named after the Source. The fetch is one signed request per page of 1000 nodes, run one after another under a single 5-minute deadline for the whole fetch. A node is identified by its `name` (or `fqdn` when it has no name) and listed once. A node attribute that the server cannot supply (reported as an `ERROR - ...` value) or that is not a string counts as absent. A node with neither a `name` nor an `fqdn` fails the Scope and the error names its position.

Failure is all-or-nothing: any failed page fails the Scope, keeps the Hosts from the last good Sync and marks the Scope Stale (`hh sources` shows the error). `hh` makes no retries within a Sync.

### Chef errors

`hh sources` shows one of these lines for a failed Chef Scope (`<host>` is the server's host, never key material):

| Line | Meaning |
| --- | --- |
| `authentication failed: synchronise this host's clock` | The server rejected the request's timestamp. |
| `authentication failed for client <name>: <server message>` | The name or key is wrong, or the client lacks access. |
| `not authorised for this organization on <host>; check chef_server_url` | HTTP 403. A wrong organization in the URL also gives this. |
| `<server message>; check chef_server_url` | HTTP 404. |
| `Chef rejected the query: <server message>` | HTTP 400: the `query` is malformed. |
| `Chef server error (<status>): <server message>` | HTTP 5xx. With no JSON message the line is `Chef server error (503 Service Unavailable)`, the status line only. |
| `TLS verification failed: <x509 error>; set ssl_ca_file to trust the server's CA` | The certificate is not trusted. |
| `timed out after 5m0s` | The whole fetch exceeded the deadline. |
| `chef row <n>: <template>: ...` | A Template failed to run on that node. A node whose `host_name` renders empty is not an error: its Host is dropped. |
| `chef source: ...` | Credentials could not be resolved: unset keys and where `hh` looked (profile name and file), an unreadable key or CA file (by path), a non-`https://` URL, or a rejected `:verify_none`. |

**`relbase`** reads Relbase's `/mysqld` endpoint (Relbase is Etsy's registry of MySQL/Vitess database hosts) with one anonymous GET per Sync: no tool, no credentials, a 30-second timeout. One Source is one Scope, named after the Source.

| Key | Meaning |
| --- | --- |
| `url` | Required. The complete `/mysqld` endpoint: an absolute `http` or `https` URL whose path ends in `/mysqld`, such as `https://relbase.example.com/mysqld`. A base URL, another endpoint or a trailing slash is a config error that names the `.../mysqld` form. The path rule ignores a query string, so a URL with its own query string works when `query` is unset. |
| `query` | Optional. A plain query string, without the leading `?`, appended to `url`: `db_class=acme_carts&side=A`. See [Narrowing a Relbase Source](#narrowing-a-relbase-source). |

Each `data` row of the answer is handed to the Source's Templates as `.`: `host`, `enabled`, `side`, `db_class`, `dataset`, `zone`, `is_vitess_native`, `dbs` (a map keyed by database name), `vitess` (a map of tablets under the same keys as `dbs`, each with `vt_keyrange`, `vttablet_port` and `tablet_type`) and the rest of the row. The entry must write `host_name`, `keys` and `tile`; `hh example-config` prints a working set, and the comments there are the reference. There are no built-in defaults. The Example names each Host by its `host` FQDN, links on it, shows `enabled`, `side`, `db_class`, `dataset`, `zone` and `is_vitess_native` as rows and draws one Row group for each database, headed by its `dbs` key, with `db`, `tablet_type`, `keyrange` and `vttablet_port` (a database with no `vitess` entry shows only `db`). Relbase says `master` where Vitess says `primary`, so the Example shows a master tablet's `tablet_type` as the one value `master/primary`: `tablet_type:master` and `tablet_type:primary` both find it and Tab offers it, but `tablet_type:master$` does not. A `supergrep` row in each database's box holds the tablet as Supergrep logs it, `keyspace.shard.type` (`acme_shard.b7bc-b800.primary`): a Free term is matched against one field at a time, so only a row holding the whole string lets you paste it from a log and find the tablet. Leave off the log line's trailing colon, which would make the paste a Filter term with no value. Disabled rows are included, so `enabled:true` keeps the live ones; the A and B sides of a database are separate Hosts. A row with no `host` names no Host and is dropped. A host that GCP or Chef also reports under the same FQDN is one Host, with a tile per Source.

Failure is all-or-nothing: an answer that is not HTTP 2xx, has a `status` other than `success`, cannot be parsed, or does not arrive within the timeout fails the Scope, keeps the Hosts from the last good Sync and marks the Scope Stale (`hh sources` shows the error). A `success` answer is authoritative: a host that left Relbase is gone at the next Sync, and one with no rows empties the Scope. `hh sync` reports `relbase: ok (1 scopes, 40 hosts)`, with `, N excluded` when `exclude_hosts` dropped rows.

## Excluding hosts

Any `[[source]]` may set `exclude_hosts`, a list of regexes. During Sync, an Observation whose name matches one is dropped and never reaches the Cache. `hh sync` counts the drops: `chef: ok (1 scopes, 28 hosts, 2 excluded)`. The [demo](assets/demos/exclude_hosts.gif) excludes the stage web Hosts from a Chef Source: `hh sync` reports `2 excluded`, and `hh search web-04` then finds it only in the other Sources (`ansible,gcp`).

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
- Editing the list, a Chef or Relbase Source's `query`, a Chef Source's `chef_server_url`, a Relbase Source's `url`, a GCP or Chef Source's `fields`, a GCP Source's `inventory_packages`, or any of its `host_name`, `keys` and `tile` Templates, makes that Source's Scopes Stale, so the next background Sync (or `hh sync`) applies it. Changing a Chef Source's `client_name`, `client_key`, `profile` or `ssl_ca_file` does not: the next Sync uses them.
- This is separate from a `gcp` Source's `exclude`, which takes globs on project IDs.

## Narrowing a Chef Source

`exclude_hosts` drops nodes after `hh` has fetched them all. To fetch fewer, set `query` on a Chef Source: a [Chef search](https://docs.chef.io/infra_language/search/) query, default `*:*`, sent to the Chef server's node search. The Chef server evaluates it, so a narrow query also makes Sync faster.

```toml
[[source]]
name = "chef"
type = "chef"
query = "name:*.mysql-* OR name:*.redis-*"
```

- Chef search is Lucene syntax, not regex: `*` and `?` wildcards (a leading `*` is allowed), `AND`, `OR`, `NOT`, and parentheses.
- Match on `name:`, the node name, which is the FQDN on GCP nodes. `fqdn:` can match nothing on nodes that report no `fqdn` attribute (seen on policyfile nodes).
- Other useful fields: `chef_environment:prod`, `role:web`.
- Surrounding whitespace is ignored, so a TOML multi-line string (`query = """` ... `"""`) works. Chef itself rejects it, so `hh` trims it.
- A query with no `:` is a free-text term and is fuzzed: `web` is sent as `tags:*web* OR roles:*web* OR fqdn:*web* OR addresses:*web* OR policy_name:*web* OR policy_group:*web*` (the rewrite knife applied, kept for compatibility). A query containing `:` is sent unchanged.
- Test a query before syncing: set it and run `hh sync`, then `hh sources`. A malformed query shows `Chef rejected the query: ...`; one that matches nothing empties the Scope.
- `query` and `exclude_hosts` combine: the query picks what is fetched, then `exclude_hosts` drops from that.

## Narrowing a Relbase Source

`exclude_hosts` drops rows after Relbase has returned them all. To fetch fewer, set `query` on a Relbase Source: a plain query string, as a browser shows it after the `?`. `hh` appends it to `url` with a `?` and sends it verbatim. Relbase evaluates it, so a narrow query also makes Sync faster and smaller.

```toml
[[source]]
name = "relbase"
type = "relbase"
url = "https://relbase.example.com/mysqld"
query = "db_class=acme_carts&side=A"
```

- Write it without a leading `?`. Nothing is encoded or reordered, so encode any character that needs it yourself.
- Narrowing has one place. A `url` that already carries a query string (a pasted browser URL such as `https://relbase.example.com/mysqld?db_class=acme_carts`) works when `query` is unset and is sent unchanged. Setting both is a config error: `url "..." already has a query string; set query or put it in url, not both`.
- Surrounding whitespace is ignored, so a TOML multi-line string (`query = """` ... `"""`) works. An empty `query` narrows nothing.
- Relbase ignores a parameter name it does not know, so a misspelled parameter returns every row. `hh` does not warn about it.
- A repeated parameter keeps only its last value (`side=A&side=B` means `side=B`), so there is no OR across values in one Source. For that, configure a second `relbase` Source with its own `query`; a host both return is one Host with a tile per Source.
- A query that matches no row is a success with no rows, so it empties the Source: `hh sync` reports `relbase: ok (1 scopes, 0 hosts)` and no warning is given. Check a query first: `curl -s 'https://relbase.example.com/mysqld?db_class=acme_carts&side=A'` shows the rows it would fetch.
- `query` and `exclude_hosts` combine: the query picks what is fetched, then `exclude_hosts` drops from that.

## Files and environment

| What | Default | Override |
| --- | --- | --- |
| Config | `~/.config/hh/config.toml` | `--config`, `HH_CONFIG`, `XDG_CONFIG_HOME` |
| Cache (SQLite) | `~/.cache/hh/cache.db` | `XDG_CACHE_HOME` |
| Samples (`hh sample`) | `~/.cache/hh/samples/<source>.json` | `XDG_CACHE_HOME` |
| Background sync log | `~/.local/state/hh/sync.log` | `XDG_STATE_HOME` |

The Cache is disposable. `hh clear-cache` deletes it and `hh sync` refills it. `HH_GCP_ENDPOINT` exists only in test builds; the shipped binary ignores it.

`hh sample <source> [--count N] [--host NAME] [--scope SCOPE]` fetches the Source live and saves a Sample: the raw responses of the first N Hosts (default 3, in name order), or of the one Host `host_name` names `NAME`, from the one Scope named. It prints every path in the Sample with an example value, in the syntax `fields` takes: `a.b.c` for Chef and the other Sources (a path through a key that contains a dot is left out, since `fields` cannot name it), `a/b/c` for GCP, which reads through lists. Chef is asked for whole nodes and the paths are those of the merged node; GCP is asked for whole instances, plus the Software inventory when `inventory_packages` is set, with every package kept so that `hh config check` can apply your globs. A Scope that fails is reported and the others are still sampled. The Sample is private (mode 0600), is never part of the Cache, and `hh clear-cache` leaves it.

`hh config check` renders every Template of every Source against that Source's Sample, offline and whatever the Sync state. It applies `fields` first (Chef's whole nodes are cut down to the results, GCP's instances to the listed fields, and their `.inventory.packages` to the `inventory_packages` globs), so a Template reading something `fields` does not ask for is reported. It reports a missing Sample, a `host_name` that is blank or repeated, a Template that fails for a Host, and a key, or a `tile` that renders no row, that is empty for every sampled Host. Where such a Template reads a path that is in no sampled Host it adds "likely typo". Any problem exits 1. A tile label that is empty for every sampled Host is only a hint, printed as `hint: tile label "x" is empty for every sampled Host`, and does not fail the run. `hh example-config <type>` (inventory, gcp, chef or relbase) prints just that type's entry, to append to your config.

## Upgrading

The Cache layout changed when Sources stopped overriding one another. `hh` treats a Cache written by an older version as empty, so every Scope is Due and the first Sync after upgrading refetches everything. It did the same when only GCP kept Labels: Relbase, inventory and Chef now give multi-valued Attributes instead. Remove `source_priority`, `environment_var`, `os_var`, `environment_labels` and `os_label` from your config first: unknown keys are an error, so a config that still sets them fails to load.

Merging by FQDN (so that a Relbase row and the GCP instance of that name are one Host) changed the layout again. This time the merged Hosts are rebuilt from the cached Observations the first time `hh` reads the Cache; no Sync is needed.

## How syncing works

`hh search` and the picker read only the Cache, never a Source. A Scope (one GCP project, one inventory file, one Chef server or one Relbase server) is Stale when its data is older than `stale_after`, its last Sync failed, or its `exclude_hosts`, its Chef or Relbase `query`, its Chef `chef_server_url`, its Relbase `url`, its `fields` (GCP and Chef) or any of its Templates changed. A Template edit marks the Scope Stale but never reshapes cached data: the Cache holds what the Templates rendered, so only a Sync applies the edit. Sources you remove from the config are dropped from the Cache whenever `hh` opens it (`sync`, `search`, `sources` and connecting), so two `--config` files that share one Cache (the same `XDG_CACHE_HOME`) each drop the other's Sources; give each its own. With `auto_sync = true`, a detached background Sync refetches due Scopes while you work. Without it, run `hh sync` yourself. If a Sync is already running, `hh sync` waits for it.
