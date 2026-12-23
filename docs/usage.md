# Usage

Everything `hh` does at the command line. Back to the [README](../README.md).

- [Commands](#commands)
- [Shell completion](#shell-completion)
- [Shell integration](#shell-integration)
- [Queries](#queries)
- [JSON output](#json-output)
- [Connecting](#connecting)
- [Picker keys](#picker-keys)
- [Exit codes](#exit-codes)

## Commands

```sh
hh                         # open the picker over every host
hh web prod                # search; connect straight away if one host matches
hh admin@web prod          # same, connecting as user "admin"
hh web -- -A -L 8080:localhost:80   # everything after -- goes to ssh untouched
hh connect web prod        # "connect" is optional

hh search web              # print the matching FQDNs, one to a line; never connects
hh search --long web       # a table with the address and Sources
hh search web | xargs -I{} ssh {} uptime   # the names pipe into other programs
hh search --json policy_group:prod  # machine-readable output
hh sync                    # pull every Source into the Cache
hh sync chef               # pull only the named Source(s)
hh sources                 # show each Source and Scope: last sync, staleness, host count, errors
hh sources --json          # the same, machine-readable
hh sample chef             # fetch a Source live and save a Sample of its first Hosts
hh config check            # render every Template against the Samples, offline
hh clear-cache             # delete the Cache; the next sync refills it
hh completion zsh          # print a shell completion script (zsh or bash)
hh init zsh                # print the shell integration (zsh or bash)
hh example-config          # print a sample config.toml with every setting
hh --help                  # the commands and flags (-h works too)
hh --version
```

`hh sync --background` is internal: it is how `auto_sync` starts a detached Sync, and you do not run it yourself. `hh sample` and `hh config check` are described under [Files and environment](configuration.md#files-and-environment).

`hh sources --json` prints an array with one object for each Source, with its Scopes nested:

```json
[
  {
    "name": "chef",
    "type": "chef",
    "stale": false,
    "hosts": 2179,
    "last_sync": "2026-10-30T13:20:06-04:00",
    "last_duration_ms": 8960,
    "scopes": [
      {
        "scope": "chef",
        "status": "ok",
        "stale": false,
        "hosts": 2179,
        "last_attempt": "2026-10-30T13:20:06-04:00",
        "last_sync": "2026-10-30T13:20:06-04:00",
        "last_duration_ms": 8960
      }
    ]
  }
]
```

A Source's `last_sync` is the oldest last success across its Scopes and its `last_duration_ms` the sum of theirs; either is `null` when unknown. A Scope's `last_sync` is `null` if it has never succeeded, and its `error` is present only when its last Sync failed.

Every `[settings]` key also has a flag that replaces it for one run, before or after the command:

```sh
hh --picker-layout side-by-side    # a different Picker layout, config file untouched
hh sync --stale-after 1h           # treat data older than an hour as Stale
hh --no-warn-stale search web      # booleans take --key and --no-key
```

![A config file that holds only Sources, then hh run with two or three Setting flags: the Picker changes with each, the file does not.](assets/demos/flag_overrides.gif)

See [Overriding a setting with a flag](configuration.md#overriding-a-setting-with-a-flag).

On a terminal, `hh sync` draws a line per Scope, a progress bar with a running time, a runtime per Source and a total. Piped output and `--background` print none of that.

![hh sync on a terminal: a line per Scope, a progress bar with a running time while the slow Chef Source runs, then a runtime per Source and the total.](assets/demos/sync_progress.gif)

## Shell completion

Add one line to your rc file to get TAB completion for subcommands and flags:

```sh
eval "$(hh completion zsh)"    # ~/.zshrc
eval "$(hh completion bash)"   # ~/.bashrc
```

The scripts offer only subcommands and flags. They never read the config or the Cache, so TAB never starts a Sync, calls GCP, Chef, Relbase or an inventory, or prints a warning, and Host names are not completed (see [ADR 0001](adr/0001-hand-written-shell-completion.md)). If you `alias hh=hstr`, run `unalias hh` first.

## Shell integration

To craft a query in the Picker and then keep it as a command, add one line to your rc file:

```sh
eval "$(hh init zsh)"    # ~/.zshrc
eval "$(hh init bash)"   # ~/.bashrc
```

Open `hh`, narrow the Hosts down, then press F3. The Picker closes and your prompt comes back with `hh search devdbfailover` typed in, ready to edit or run. The terms are quoted for the shell where they need it, so `!staging` arrives as `'!staging'`.

F4 does the same for `hh exec`: the prompt comes back with `hh exec devdbfailover -- ` typed in and the caret after the space, so you only type the Remote command. Add `--dry-run` before the `--` to see the ssh lines first.

A program cannot type into its parent shell's prompt, so `hh init` prints a small `hh` shell function that runs the real `hh`, then puts the line on the prompt. The function tells `hh` where to leave the line in `$HH_PROMPT_FILE`. Without it, F3 and F4 print the line to stdout, a note about `hh init` to stderr, and exit 0. They do nothing while the query is empty, and only the query is handed over: a `user@` prefix, `--addr` and ssh arguments are dropped.

- zsh puts the line on the prompt with `print -rz`.
- bash has no such call, so the function binds a readline macro to the terminal's status reply (`ESC [ 0 n`) and asks for that reply. A terminal that does not answer leaves the prompt empty.

## Queries

A query is split on whitespace into terms, and a Host must satisfy every term.

**Filter terms** name a field and a value, as `key:value` or `key=value`. The first `:` or `=` splits the field from the value, so `policy=a:b` has the value `a:b` and `url:http://x=y` has the value `http://x=y`. A term with no separator, an empty field or an empty value is a free term instead.

- Built-in keys: `name` (the name or an alias), `addr`, `address` and `ip` (any address) and `source` (a Source's name or type). A built-in key wins over a row label with the same name.
- Any other key matches the label of a row a Source's tile shows (a name and one or more values; a term matches a row if it matches any one of its values), such as `policy_group:prod`, `ansible_user:deploy`, `db_class:acme_carts` or `tablet_type=master`. A row's key is its label with case folded and each whitespace character, `:` and `=` turned into `_`, so a row labelled `Machine type` answers to `machine_type`. `-`, `_` and `.` count as the same separator in a key, and a key matches the end of a longer one by whole dot-separated segments: `policy-name` and `policy_name` both find the row `policy_name`. A Source adds no prefix to its keys: the keys are the labels of the lines of the `tile` Template in your config (the Example config's, printed by `hh example-config`, give Chef's `platform_version`, `policy_group` and `policy_name`, an inventory's `group`, and so on; see [configuration.md](configuration.md#source)), and the Host detail draws the rows as stored.
- Values match case-insensitively as substrings, for every key including `source`. End a value with `$` to require a whole-value match for any key: `name:web1$`, `source:gcp$`, `environment:prod$` (without it, `environment:prod` also finds `preprod`, and `source:gcp` also finds a Source named `gcp-eu`). A value Choice from the picker's Completion box already ends in `$`.
- A value of just `*` matches any value: `environment:*` finds Hosts that have an `environment` row with at least one value (a row with no values, or only empty ones, does not count as having the key). It works for the built-in keys too (`addr:*`). To find a row whose value is a literal `*`, end it with `$`: `environment:*$` is the exact value `*`.
- A key that no built-in key or row label in the Cache has is reported on stderr, with the nearest known key when one is close: `hh: unknown filter key "policy-nmae" (did you mean "policy_name"?)`. The picker shows the same wording (without the `hh: ` prefix) on the query line once the term has a separator and a value character. An empty Cache reports nothing.

**Negation.** A leading `!` keeps the Hosts a term would not: `!environment:prod`, `!web`, `!source:gcp` (no GCP tile). It is whole-host, so a Host is dropped if any of its tiles has a matching row; `!environment:prod` also drops a Host whose Chef tile says `prod` even if its GCP tile has no `environment`. Values match as for a positive term, so `!environment:prod` also drops `preprod` and `!environment:prod$` does not. A negated free term is a plain substring match (no `wb1`-style or typo matching) and highlights nothing, so `wb1` and `!wb1` can both keep `web1`; only filter terms split the Hosts exactly in two. Together with `*` it finds what is missing: `!environment:*` is every Host with no `environment` row. A `!` with nothing after it, or `!key:` with no value yet, constrains nothing (completing `!env` offers `!environment:`, and `*` is never offered: type `!environment:*` yourself), and an unknown key is reported for a negated term too. Negation does not nest: a term that starts `!!` constrains nothing and is reported (`hh: double negation "!!web": use a single "!"`; the picker shows the same wording on the query line). Your shell may treat a bare `!` specially, so quote it on the command line: `hh '!environment:prod'`. The picker needs no quoting.

**Free terms** match names, addresses, Source names and row values. A term of 4 or more characters also tolerates one typo (a missing, extra or wrong character, or two swapped neighbours) in a host name or alias, never in a row value.

Results are ranked best first in fixed tiers: a name or alias that contains the term, a name or alias that contains its characters in order (`wb1` finds `web1`), a row, address or Source name that contains it, then a name or alias within one typo. A Host takes the tier of its worst term, and ties go to the Host name. Typos are a fallback: when any Host matches without one, Hosts that match only through a typo are left out, so `dbstore3155` finds that host and not every other `dbstore31xx`.

Sources never override one another. Observations from different Sources are one Host when they share an IP address or the same FQDN (a short name such as `web1` never links by name): a Relbase row and the GCP instance of that name are one Host with a tile each. Each Source reports what its rows render, and the Host detail shows them in that Source's tile as stored. No row name is special: `environment`, `os`, `ssh_user` and `ssh_port` are rows only if you write them.

## JSON output

`hh search --json` prints an array of Hosts:

```json
[
  {
    "name": "web1.example.com",
    "aliases": ["web1"],
    "addresses": [{"kind": "internal", "value": "10.0.0.5"}],
    "sources": [
      {
        "source": "inv",
        "source_type": "inventory",
        "scope": "/home/me/inventory/hosts.ini",
        "name": "web1",
        "stale": false,
        "keys": ["10.0.0.5"],
        "addresses": [{"kind": "internal", "value": "10.0.0.5"}],
        "rows": [
          {"label": "ansible_user", "values": "deploy"},
          {"label": "group", "values": ["web", "frontend"]}
        ]
      }
    ]
  }
]
```

A Host has a name, aliases, addresses and `sources` (plus `"unaddressed": true` when no Source knows an address). Each entry in `sources` is one Source's Observation, in tile order (inventory, chef, gcp, relbase, then Source name, Scope, name), with its Merge `keys`, its own addresses and its `rows`. A row's `values` is a string when the row has one value and an array of strings when it has several; a row in a Row group carries a `group`.

## Connecting

- With one match, `hh` connects. With several, it opens the picker if stdin and stderr are terminals; otherwise it prints the matching FQDNs, one to a line, and exits 4.
- `--dry-run` prints the ssh command instead of running it.
- `--addr KIND|ADDRESS` chooses the address: `internal`, `external`, `name`, or a literal address. `ansible_host` is no longer a kind and is a usage error.
- By default an FQDN beats any IP. Set `address_preference` to change that.
- `hh` runs ssh with an FQDN or IP and nothing else: no `-l` and no `-p`, so the user and port come from your ssh config. (`hh admin@web` still connects as `admin`.) `hh` also runs `ssh -G` to see whether your ssh config has a block for the host. If it does, `hh` connects by plain name. Disable this with `probe_ssh_config = false`.

![hh web-01.prod connects to its FQDN; hh --address-preference internal web-01.prod connects to the internal address 10.10.0.11.](assets/demos/address_preference.gif)

## Picker keys

| Key | Action |
| --- | --- |
| Type, Backspace, Delete | Edit the query; the search re-runs on every edit |
| Up / Down, Ctrl-P / Ctrl-N | Move the selection |
| PgUp / PgDn | Move the selection by one page; stops at the first or last host |
| Enter | Connect to the selected host (or accept the highlighted Choice while the Completion box is open) |
| Tab / Shift-Tab | Complete the Filter term at the caret, then step to the next / previous Choice |
| Esc, Ctrl-C | Cancel (exit 1); Esc first closes the Completion box |
| `?` or F1 | Open the Help box, a list of these keys (`?` only while the query is empty; the last Key hint reads `?: help`, or `F1: help` once you have typed) |
| Ctrl-T / F2 | Open the [Theme modal](ui.md#theme-modal) |
| F3 | Close the Picker and hand `hh search <query>` to the shell (needs the [shell integration](#shell-integration) to land on the prompt; otherwise it is printed) |
| F4 | Close the Picker and hand `hh exec <query> -- ` to the shell, with the caret after the space for the Remote command (same shell integration; otherwise it is printed) |
| Ctrl-W | Delete the previous term |
| Ctrl-D | Delete the character under the caret |
| Ctrl-U / Ctrl-K | Delete to the start / end of the line |
| Left / Right, Home / End | Move the caret (Ctrl-B/F and Ctrl-A/E also work) |
| Ctrl-Left / Ctrl-Right, Alt-Left / Alt-Right, Alt-B / Alt-F | Move by word |

See [ui.md](ui.md) for the layout.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | OK |
| 1 | Error, missing or invalid config, or the picker was cancelled |
| 2 | Usage error |
| 3 | No match |
| 4 | Several matches and no terminal to choose on |
| 5 | `hh sync` finished but a Scope failed |
| 6 | `hh exec` ran, but at least one Host did not succeed: its Remote command exited with a status other than 0 or 255, it timed out (`--timeout`), or it was unreachable (the Host has no Address, or the process exited 255; ssh uses 255 for its own failures, and a Remote command that exits 255 cannot be told from that, so it is reported as unreachable too) |
| 130 | Interrupted while waiting for another sync |
