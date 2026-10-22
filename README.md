<p align="center">
  <img src="docs/assets/mascot.svg" alt="Hank, the helium-hellbender mascot: a happy purple hellbender peeking out of a terminal, tethered to a glowing helium star" width="160">
</p>

# helium-hellbender

`hh` searches hosts from GCP, Chef and Ansible inventories in a local cache and starts ssh to the one you pick. Type a few letters of a name, an IP or a label, and `hh` finds the host without you needing to know its FQDN.

- [Prerequisites](#prerequisites)
- [Install](#install)
- [Quick start](#quick-start)
- [Usage](#usage)
- [Configuration](#configuration)
- [Scheduled background sync](#scheduled-background-sync)
- [Troubleshooting](#troubleshooting)
- [Known issues and limitations](#known-issues-and-limitations)
- [Contributing](#contributing)
- [License](#license)

## Prerequisites

`hh` runs on macOS and Linux (amd64 and arm64). Windows is not supported.

| You need | When |
| --- | --- |
| `ssh` on your `PATH` | Always. `hh` hands the connection to it. |
| `gcloud` | Only for `gcp` Sources. `hh` runs `gcloud auth application-default print-access-token` once per Sync and stores no credentials. |
| `knife` | Only for `chef` Sources. Chef authentication, profile and config are knife's own. |
| Go (version in `go.mod`) | Only to build from source. No C toolchain is needed. |

## Install

### Build from source

```sh
git clone https://github.com/tspotts/helium-hellbender.git
cd helium-hellbender
make build        # writes ./hh
```

Move `./hh` somewhere on your `PATH`, for example `mv hh ~/.local/bin/`.

### Prebuilt binaries

Tagging `v*` publishes tar.gz archives for darwin and linux (amd64 and arm64) to [GitHub Releases](https://github.com/tspotts/helium-hellbender/releases), named `hh_<version>_<os>_<arch>.tar.gz`. No release has been published yet, so build from source for now.

## Quick start

1. Create `~/.config/hh/config.toml` with at least one Source:

   ```toml
   [[source]]
   name = "chef"
   type = "chef"
   ```

   If the file is missing, `hh` prints its path and an example config, then exits.

2. For GCP Sources, authenticate once: `gcloud auth application-default login`.

3. Run `hh`. The first run has an empty Cache, so it syncs first (`hh: cache is empty, syncing...`) and then opens the picker.

## Usage

```sh
hh                         # open the picker over every host
hh web prod                # search; connect straight away if one host matches
hh admin@web prod          # same, connecting as user "admin"
hh web -- -A -L 8080:localhost:80   # everything after -- goes to ssh untouched
hh connect web prod        # "connect" is optional

hh search web              # print matches as a table, never connects
hh search --json chef.policy_group:prod  # machine-readable output
hh sync                    # pull every Source into the Cache
hh sync chef               # pull only the named Source(s)
hh sources                 # show each Source and Scope: last sync, staleness, host count, errors
hh clear-cache             # delete the Cache; the next sync refills it
hh completion zsh          # print a shell completion script (zsh or bash)
hh --version
```

### Shell completion

Add one line to your rc file to get TAB completion for subcommands, flags, Source names and Host names (FQDNs and aliases):

```sh
eval "$(hh completion zsh)"    # ~/.zshrc
eval "$(hh completion bash)"   # ~/.bashrc
```

Host names come from the Cache only, so TAB never starts a Sync, calls GCP, Chef or an inventory, or prints a warning. With no Cache yet it offers nothing. At most 300 Hosts are offered, matched by prefix. If you `alias hh=hstr`, run `unalias hh` first.

### Queries

A query is split on whitespace into terms, and a Host must satisfy every term.

**Filter terms** name a field and a value, as `key:value` or `key=value`. The first `:` or `=` splits the field from the value, so `policy=a:b` has the value `a:b` and `url:http://x=y` has the value `http://x=y`. A term with no separator, an empty field or an empty value is a free term instead.

- Built-in keys: `name` (the name or an alias), `addr`, `address` and `ip` (any address) and `source` (a Source's name or type). A built-in key wins over a label or Attribute with the same name.
- Any other key matches a label or an Attribute (a name and value a Source collected about the Host), such as `chef.policy_group:prod`, `ansible_user:deploy` or `chef.policy_name:counter`. `-`, `_` and `.` count as the same separator in a key, and a key matches the end of a longer one by whole dot-separated segments: `policy-name`, `policy_name` and `chef.policy_name` all find the Attribute `chef.policy_name`.
- Values match case-insensitively as substrings, except `source`, which matches the whole value. End a value with `$` to require a whole-value match for any key: `name:web1$`, `environment:prod$` (without it, `environment:prod` also finds `preprod`).
- A key that no built-in key, label or Attribute in the Cache has is reported on stderr, with the nearest known key when one is close: `hh: unknown filter key "policy-nmae" (did you mean "policy_name"?)`. The picker shows the same hint on the query line once the term has a separator and a value character. An empty Cache reports nothing.

**Free terms** match names, addresses, labels, Source names and Attribute values. A term of 4 or more characters also tolerates one typo (a missing, extra or wrong character, or two swapped neighbours) in a host name or alias, never in a label or an Attribute.

Results are ranked best first in fixed tiers: a name or alias that contains the term, a name or alias that contains its characters in order (`wb1` finds `web1`), a label, address or Attribute that contains it, then a name or alias within one typo. A Host takes the tier of its worst term, and ties go to the Host name.

Sources never override one another. Each Source reports what it collected as Attributes, and the Host detail shows them in that Source's tile as collected. `environment`, `os`, `ssh_user` and `ssh_port` are not special: the inventory's `ansible_user` and `ansible_port` are Attributes, as are Chef's `chef.policy_group` and `chef.platform`.

### JSON output

`hh search --json` prints an array of Hosts:

```json
[
  {
    "name": "web1.example.com",
    "aliases": ["web1"],
    "addresses": [{"kind": "ansible_host", "value": "10.0.0.5"}],
    "labels": ["group=web"],
    "sources": [
      {
        "source": "inv",
        "source_type": "inventory",
        "scope": "/home/me/inventory/hosts.ini",
        "name": "web1",
        "stale": false,
        "addresses": [{"kind": "ansible_host", "value": "10.0.0.5"}],
        "labels": ["group=web"],
        "attributes": {"ansible_host": "10.0.0.5", "ansible_user": "deploy"}
      }
    ]
  }
]
```

A Host has a name, aliases, addresses, labels and `sources` (plus `"unaddressed": true` when no Source knows an address). Each entry in `sources` is one Source's Observation, in tile order (inventory, chef, gcp, then Source name, Scope, name), with its own addresses, labels and `attributes`.

### Connecting

- With one match, `hh` connects. With several, it opens the picker if stdin and stderr are terminals; otherwise it prints the table and exits 4.
- `--dry-run` prints the ssh command instead of running it.
- `--addr KIND|ADDRESS` chooses the address: `ansible_host`, `internal`, `external`, `name`, or a literal address.
- By default an FQDN beats any IP. Set `address_preference` to change that.
- `hh` runs ssh with an FQDN or IP and nothing else: no `-l` and no `-p`, so the user and port come from your ssh config. (`hh admin@web` still connects as `admin`.) `hh` also runs `ssh -G` to see whether your ssh config has a block for the host. If it does, `hh` connects by plain name. Disable this with `probe_ssh_config = false`.

### Picker keys

| Key | Action |
| --- | --- |
| Type, Backspace, Delete | Edit the query; the search re-runs on every edit |
| Up / Down, Ctrl-P / Ctrl-N | Move the selection |
| PgUp / PgDn | Move the selection by one page; stops at the first or last host |
| Enter | Connect to the selected host |
| Esc, Ctrl-C | Cancel (exit 1) |
| Ctrl-W | Delete the previous term |
| Ctrl-D | Delete the character under the caret |
| Ctrl-U / Ctrl-K | Delete to the start / end of the line |
| Left / Right, Home / End | Move the caret (Ctrl-B/F and Ctrl-A/E also work) |
| Ctrl-Left / Ctrl-Right, Alt-Left / Alt-Right, Alt-B / Alt-F | Move by word |

See [docs/ui.md](docs/ui.md) for the layout.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | OK |
| 1 | Error, missing or invalid config, or the picker was cancelled |
| 2 | Usage error |
| 3 | No match |
| 4 | Several matches and no terminal to choose on |
| 5 | `hh sync` finished but a Scope failed or was partial |
| 130 | Interrupted while waiting for another sync |

## Configuration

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

### `[settings]`

| Key | Default | Meaning |
| --- | --- | --- |
| `auto_sync` | `false` | When true, `hh` starts a detached background Sync whenever a Scope is due. |
| `stale_after` | `"12h"` | How old a Scope's data may get before it is Stale. |
| `retry_after` | `"1h"` | Backoff before retrying a Scope whose last Sync failed. |
| `warn_stale` | `true` | Warn on a terminal when cached data is Stale. |
| `address_preference` | unset | Order of `ansible_host`, `internal`, `external`, `name`. Unset means an FQDN first, then that order. |
| `probe_ssh_config` | `true` | Check your ssh config for a block for the host, and connect by plain name when one exists. |
| `picker_layout` | `"stacked"` | Picker Layout: `"stacked"` puts the Host detail below the Host list; `"side-by-side"` puts it in a pane to the right; `"auto"` is side by side when the terminal is at least 100 columns wide and stacked when narrower. See [docs/ui.md](docs/ui.md). |
| `tile_flow` | `"strips"` | How the Host detail arranges Source tiles: `"strips"` draws Tile strips whose tiles share a height; `"columns"` draws every tile at the size it needs in Tile columns, filled in tile order; `"packed-columns"` does the same in columns of balanced height, a later small tile filling a gap under an earlier column. See [docs/ui.md](docs/ui.md). |
| `picker_highlight` | `"underline"` | How the Picker draws the Highlight: `"underline"` (bold and underlined, works without colour), `"amber"`, `"pill"`, `"orchid"`, `"cyan"`, the gradients `"sunset"`, `"aurora"`, `"ocean"` and `"ember"`, or the animated `"shimmer"`, `"rainbow"`, `"tide"`, `"borealis"`, `"lava"`, `"pulse"`, `"scanner"`, `"sparkle"`, `"matrix"`, `"fire"`, `"disco"`, `"heartbeat"`, `"glitch"`, `"neon"`, `"comet"`, `"frost"`, `"wave"`, `"plasma"`, `"lightning"`, `"candle"`, `"stardust"`, `"ripple"`, `"barber"`, `"marquee"`, `"synthwave"`, `"toxic"` `"gilded"` and `"cursor"`. See [docs/ui.md](docs/ui.md#highlight-styles). |

### `[[source]]`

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

### Excluding hosts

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

### Narrowing a Chef Source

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

### Files and environment

| What | Default | Override |
| --- | --- | --- |
| Config | `~/.config/hh/config.toml` | `--config`, `HH_CONFIG`, `XDG_CONFIG_HOME` |
| Cache (SQLite) | `~/.cache/hh/cache.db` | `XDG_CACHE_HOME` |
| Background sync log | `~/.local/state/hh/sync.log` | `XDG_STATE_HOME` |

The Cache is disposable. `hh clear-cache` deletes it and `hh sync` refills it. `HH_GCP_ENDPOINT` exists only in test builds; the shipped binary ignores it.

### Upgrading

The Cache layout changed when Sources stopped overriding one another. `hh` treats a Cache written by an older version as empty, so every Scope is Due and the first Sync after upgrading refetches everything. Remove `source_priority`, `environment_var`, `os_var`, `environment_labels` and `os_label` from your config first: unknown keys are an error, so a config that still sets them fails to load.

### How syncing works

`hh search` and the picker read only the Cache, never a Source. A Scope (one GCP project, one inventory file or one Chef server) is Stale when its data is older than `stale_after`, its last Sync failed or was partial, or its `exclude_hosts` or Chef `query` changed. With `auto_sync = true`, a detached background Sync refetches due Scopes while you work. Without it, run `hh sync` yourself. If a Sync is already running, `hh sync` waits for it.

## Scheduled background sync

`hh search` and the picker read only the Cache, so a scheduled `hh sync` keeps results fresh without you waiting on one. `auto_sync = true` does something similar whenever you run `hh`; a scheduler is for a refresh on a fixed schedule, even on days you don't run `hh`. Use either or both: they share a lock, so overlapping runs are safe.

Pick the scheduler for your system: [cron](#cron) (anywhere), [launchd](#macos-launchd) (macOS) or a [systemd timer](#linux-systemd-timer) (Linux). All of them run `hh sync`.

### cron

1. Find the absolute path of the binary: `command -v hh`.
2. Find the directories holding `gcloud` and `knife` (`command -v gcloud knife`). Cron starts with a minimal `PATH`.
3. Edit your crontab with `crontab -e`:

   ```cron
   PATH=/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin
   15 * * * * /home/you/bin/hh --config /home/you/.config/hh/config.toml sync > /home/you/.local/state/hh/cron-sync.log 2>&1
   ```

   This runs `hh sync` at 15 minutes past every hour. Adjust `PATH` to include the directories from step 2, and use absolute paths: cron does not expand `~`. Create the log's directory first (`mkdir -p ~/.local/state/hh`). `>` overwrites the log each run, so it never grows.

4. Test the exact command by hand first. Run it with an empty environment to mimic cron: `env -i HOME="$HOME" PATH=/usr/bin:/bin /home/you/bin/hh sync`.

### macOS launchd

Save this as `~/Library/LaunchAgents/com.github.tspotts.hh-sync.plist`, with your own paths. launchd does not expand `~` or `$HOME`, and starts jobs with a minimal `PATH`.

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.github.tspotts.hh-sync</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Users/you/bin/hh</string>
    <string>--config</string>
    <string>/Users/you/.config/hh/config.toml</string>
    <string>sync</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin</string>
  </dict>
  <key>StartInterval</key>
  <integer>3600</integer>
  <key>RunAtLoad</key>
  <true/>
  <key>StandardOutPath</key>
  <string>/Users/you/Library/Logs/hh-sync.log</string>
  <key>StandardErrorPath</key>
  <string>/Users/you/Library/Logs/hh-sync.log</string>
</dict>
</plist>
```

Load it, and run it once to check it works:

```sh
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.github.tspotts.hh-sync.plist
launchctl kickstart -k gui/$(id -u)/com.github.tspotts.hh-sync
cat ~/Library/Logs/hh-sync.log
```

To stop it, run `launchctl bootout gui/$(id -u)/com.github.tspotts.hh-sync`. After editing the plist, `bootout` and `bootstrap` again. `RunAtLoad` syncs once at login; drop it if you don't want that. launchd appends to the log, so rotate or delete it now and then.

### Linux systemd timer

Create two user units. Put this in `~/.config/systemd/user/hh-sync.service`:

```ini
[Unit]
Description=hh sync

[Service]
Type=oneshot
Environment=PATH=%h/bin:/usr/local/bin:/usr/bin:/bin
ExecStart=%h/bin/hh sync
```

and this in `~/.config/systemd/user/hh-sync.timer`:

```ini
[Unit]
Description=Run hh sync hourly

[Timer]
OnCalendar=hourly
Persistent=true
RandomizedDelaySec=5m

[Install]
WantedBy=timers.target
```

`%h` is your home directory. Without `--config`, `hh` reads `~/.config/hh/config.toml`. Add the directories holding `gcloud` and `knife` to `PATH`. Then enable it:

```sh
systemctl --user daemon-reload
systemctl --user enable --now hh-sync.timer
systemctl --user start hh-sync.service      # run once now to check it works
journalctl --user -u hh-sync.service        # the sync report and any errors
systemctl --user list-timers hh-sync.timer  # when it last and next runs
```

`Persistent=true` runs a missed sync when the machine next boots or wakes. A Scope that fails or is partial makes `hh sync` exit 5, so the unit shows as failed in `systemctl --user status hh-sync.service`. To keep timers running when you are logged out, run `loginctl enable-linger $USER`.

### Notes for every scheduler


- `hh sync` refetches every Source (or only those you name: `hh sync chef`), whether or not they are Stale. `stale_after` and `retry_after` only control the warning and `auto_sync`.
- The log holds one line per Source, such as `chef: ok (3 scopes, 120 hosts, 4 excluded)`. Failures appear there too.
- `hh sync` exits 5 if any Scope failed or was partial, which cron ignores (systemd marks the unit failed). To be told, wrap the command in a small script that checks the exit code and alerts you.
- If another sync is running, `hh sync` waits for it, then exits 0 without syncing again.
- GCP Sources need your Application Default Credentials (`gcloud auth application-default login`) to be valid when the job runs. Chef Sources need knife to work non-interactively with your keys.
- The job runs as you, so it uses your config, your Cache and your credentials. A different user would build a separate Cache.

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| `hh` prints a path and an example config, then exits | Create the config file it names. |
| `hh` runs a different program | Run `type hh`. An alias, or another `hh` earlier on your `PATH`, is shadowing it. Remove the alias or call the binary by its path. |
| `ssh not found in PATH` | Install OpenSSH, or fix your `PATH`. |
| GCP Sync fails with an authentication error | Run `gcloud auth application-default login`. |
| Chef Sync fails or finds nothing | Run the same `knife search node '<query>' -i` yourself. `profile`, `config` and credentials are knife's. Use `name:` rather than `fqdn:` in queries. |
| `unknown config keys: ...` | A key is misspelled, or belongs to a different Source `type`. |
| A host is missing | Run `hh sources` to see per-Scope errors. Check `exclude_hosts`, Chef `query` and GCP `include`/`exclude`. |
| `hh sync` exits 5 | At least one Scope failed or was partial. `hh sources` shows which, and why. |
| The stale warning keeps appearing | Run `hh sync`, set `auto_sync = true`, or raise `stale_after`. Turn the warning off with `warn_stale = false`. |
| Background Sync seems to do nothing | For `auto_sync`, read `~/.local/state/hh/sync.log`; it is overwritten on each run. For a scheduled job, read the log you redirected to (or `journalctl --user -u hh-sync.service`). |
| The scheduled job fails but the same command works in your shell | Cron, launchd and systemd all start with a minimal `PATH`. Set `PATH` in the crontab, plist or unit so it includes `gcloud` and `knife`, and use absolute paths. |
| `several matches` and exit 4 | There is no terminal for the picker. Refine the query or pipe `hh search --json`. |
| Results look wrong or corrupt | Run `hh clear-cache`, then `hh sync`. |

## Known issues and limitations

- **No shell completion yet.** It is designed (see [ADR 0001](docs/adr/0001-hand-written-shell-completion.md)) and tracked in [#100](https://github.com/tspotts/helium-hellbender/issues/100).
- **No Windows support.** `hh` replaces itself with ssh and uses file locks that are Unix only.
- **No packaged install.** There is no Homebrew tap or install script, and no release has been tagged.
- **Only three Source types:** `gcp`, `chef` and `inventory` (Ansible INI files).
- **Chef `fqdn:` queries can match nothing** on nodes that report no `fqdn` attribute, such as policyfile nodes. Use `name:`.
- **Some test fixtures are guesses.** Chef's empty result and GCP 403 bodies are marked `UNVERIFIED` in the e2e tests until they are replaced by recordings.

Found something else? [Open an issue](https://github.com/tspotts/helium-hellbender/issues).

## Contributing

1. Open or pick an issue. Triage labels are `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human` and `wontfix`.
2. Branch from `main` with a topic name such as `docs/...` or `ci/...`, and use conventional commit prefixes (`feat:`, `fix:`, `docs:`, `ci:`).
3. Write the failing test first, then the fix.
4. Run `make check`. It runs `go vet`, `go test -count=1 ./...` and `shellcheck`. Always use `-count=1`: the e2e tests build the binary, and Go's test cache cannot see source changes.
5. Open a PR. CI runs on Ubuntu and macOS and skips markdown-only changes.

House rules, from [CODING_STANDARDS.md](CODING_STANDARDS.md):

- Use the terms in [GLOSSARY.md](GLOSSARY.md) (Host, Source, Scope, Sync, Cache, Stale) and avoid the words it says to avoid.
- Test external behaviour at the outermost edge: a fake HTTP server for GCP, and fake `knife`, `ssh` and `gcloud` on `PATH`.
- Tests of commands we run must assert the argv we build.
- Fixtures of external tools are recordings, or marked `UNVERIFIED`.
- Test-only hooks live behind the `hhtest` build tag, never in the shipped binary.

`make smoke HH=/path/to/hh` runs `scripts/smoke-live.sh` against real GCP, Chef and inventory. It needs your credentials and is opt-in; CI runs the same script only against fakes.

Design decisions are recorded in [docs/adr/](docs/adr/).

## License

[MIT](LICENSE)
