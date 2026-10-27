# Usage

Everything `hh` does at the command line. Back to the [README](../README.md).

- [Commands](#commands)
- [Shell completion](#shell-completion)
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

hh search web              # print matches as a table, never connects
hh search --json policy_group:prod  # machine-readable output
hh sync                    # pull every Source into the Cache
hh sync chef               # pull only the named Source(s)
hh sources                 # show each Source and Scope: last sync, staleness, host count, errors
hh clear-cache             # delete the Cache; the next sync refills it
hh completion zsh          # print a shell completion script (zsh or bash)
hh example-config          # print a sample config.toml with every setting
hh --version
```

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

Host names come from the Cache only, so TAB never starts a Sync, calls GCP, Chef, Relbase or an inventory, or prints a warning. With no Cache yet it offers nothing. At most 300 Hosts are offered, matched by prefix. If you `alias hh=hstr`, run `unalias hh` first.

## Queries

A query is split on whitespace into terms, and a Host must satisfy every term.

**Filter terms** name a field and a value, as `key:value` or `key=value`. The first `:` or `=` splits the field from the value, so `policy=a:b` has the value `a:b` and `url:http://x=y` has the value `http://x=y`. A term with no separator, an empty field or an empty value is a free term instead.

- Built-in keys: `name` (the name or an alias), `addr`, `address` and `ip` (any address) and `source` (a Source's name or type). A built-in key wins over a Label or Attribute with the same name.
- Any other key matches a Label (a GCP instance label) or an Attribute (a name and one or more values a Source collected about the Host; a term matches an Attribute if it matches any one of its values), such as `policy_group:prod`, `ansible_user:deploy`, `db_class:etsy_certs` or `tablet_type=master`. `-`, `_` and `.` count as the same separator in a key, and a key matches the end of a longer one by whole dot-separated segments: `policy-name` and `policy_name` both find the Attribute `policy_name`. A Source adds no prefix to its keys: Chef's are `platform_version`, `policy_group`, `policy_name`, `unaddressed`, and `tag` and `role` (one value for each of the node's tags and roles); an inventory's include `group` (one value for each group the host is in); Relbase's include `enabled`, `side`, `db_class` and `dataset`, with `db`, `keyrange` and `tablet_type` holding several values (see [configuration.md](configuration.md#source)); and the Host detail draws them as stored.
- Values match case-insensitively as substrings, except `source`, which matches the whole value. End a value with `$` to require a whole-value match for any key: `name:web1$`, `environment:prod$` (without it, `environment:prod` also finds `preprod`).
- A key that no built-in key, Label or Attribute in the Cache has is reported on stderr, with the nearest known key when one is close: `hh: unknown filter key "policy-nmae" (did you mean "policy_name"?)`. The picker shows the same wording (without the `hh: ` prefix) on the query line once the term has a separator and a value character. An empty Cache reports nothing.

**Free terms** match names, addresses, Labels, Source names and Attribute values. A term of 4 or more characters also tolerates one typo (a missing, extra or wrong character, or two swapped neighbours) in a host name or alias, never in a Label or an Attribute.

Results are ranked best first in fixed tiers: a name or alias that contains the term, a name or alias that contains its characters in order (`wb1` finds `web1`), a Label, address or Attribute that contains it, then a name or alias within one typo. A Host takes the tier of its worst term, and ties go to the Host name. Typos are a fallback: when any Host matches without one, Hosts that match only through a typo are left out, so `dbshard2155` finds that host and not every other `dbshard21xx`.

Sources never override one another. Observations from different Sources are one Host when they share an IP address or the same FQDN (a short name such as `web1` never links by name): a Relbase row and the GCP instance of that name are one Host with a tile each. Each Source reports what it collected as Attributes, and the Host detail shows them in that Source's tile as collected. `environment`, `os`, `ssh_user` and `ssh_port` are not special: the inventory's `ansible_user` and `ansible_port` are Attributes, as are Chef's `policy_group` and `policy_name` and Relbase's `enabled` and `db_class`.

## JSON output

`hh search --json` prints an array of Hosts:

```json
[
  {
    "name": "web1.example.com",
    "aliases": ["web1"],
    "addresses": [{"kind": "ansible_host", "value": "10.0.0.5"}],
    "labels": [],
    "sources": [
      {
        "source": "inv",
        "source_type": "inventory",
        "scope": "/home/me/inventory/hosts.ini",
        "name": "web1",
        "stale": false,
        "addresses": [{"kind": "ansible_host", "value": "10.0.0.5"}],
        "attributes": {"ansible_host": "10.0.0.5", "ansible_user": "deploy", "group": ["web", "frontend"]}
      }
    ]
  }
]
```

A Host has a name, aliases, addresses, labels (GCP instance labels, so empty unless a GCP Source knows the Host) and `sources` (plus `"unaddressed": true` when no Source knows an address). Each entry in `sources` is one Source's Observation, in tile order (inventory, chef, gcp, relbase, then Source name, Scope, name), with its own addresses, `attributes` and, for a GCP Source, `labels`. An Attribute is a string when the Source gave one value and an array of strings when it gave several.

## Connecting

- With one match, `hh` connects. With several, it opens the picker if stdin and stderr are terminals; otherwise it prints the table and exits 4.
- `--dry-run` prints the ssh command instead of running it.
- `--addr KIND|ADDRESS` chooses the address: `ansible_host`, `internal`, `external`, `name`, or a literal address.
- By default an FQDN beats any IP. Set `address_preference` to change that.
- `hh` runs ssh with an FQDN or IP and nothing else: no `-l` and no `-p`, so the user and port come from your ssh config. (`hh admin@web` still connects as `admin`.) `hh` also runs `ssh -G` to see whether your ssh config has a block for the host. If it does, `hh` connects by plain name. Disable this with `probe_ssh_config = false`.

![hh web-01.prod connects to its FQDN; hh --address-preference ansible_host web-01.prod connects to the inventory's address 10.10.0.11.](assets/demos/address_preference.gif)

## Picker keys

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

See [ui.md](ui.md) for the layout.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | OK |
| 1 | Error, missing or invalid config, or the picker was cancelled |
| 2 | Usage error |
| 3 | No match |
| 4 | Several matches and no terminal to choose on |
| 5 | `hh sync` finished but a Scope failed or was partial |
| 130 | Interrupted while waiting for another sync |
