# Usage

Everything `hh` does at the command line. Back to the [README](../README.md).

- [Commands](#commands)
- [Shell completion](#shell-completion)
- [Shell integration](#shell-integration)
- [Exec](#exec)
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
hh exec web -- uptime      # run a command on every matching host
hh exec web --dry-run -- uptime     # print one ssh line per host and run nothing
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
hh --help                  # the commands, examples, flags and exit codes (-h works too)
hh exec --help             # the same for exec, which has the most flags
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

F4 does the same for `hh exec`: the prompt comes back with `hh exec devdbfailover -- ` typed in and the caret after the space, so you only type the Remote command. The whole workflow is under [Exec](#from-the-picker-f4).

A program cannot type into its parent shell's prompt, so `hh init` prints a small `hh` shell function that runs the real `hh`, then puts the line on the prompt. The function tells `hh` where to leave the line in `$HH_PROMPT_FILE`. Without it, F3 and F4 print the line to stdout, a note about `hh init` to stderr, and exit 0. They do nothing while the query is empty, and only the query is handed over: a `user@` prefix, `--addr` and ssh arguments are dropped.

- zsh puts the line on the prompt with `print -rz`.
- bash has no such call, so the function binds a readline macro to the terminal's status reply (`ESC [ 0 n`) and asks for that reply. A terminal that does not answer leaves the prompt empty.

## Exec

`hh exec` runs one Remote command on every Host a Query matches, all at once up to a limit, and prints what each Host says. It replaces piping `hh search` into a separate parallel-ssh program, which reaches each Host by its name alone. `hh exec` reaches each Host the way `hh <host>` does (`address_preference`, `probe_ssh_config`, `--addr`, and a `user@` on the first Term; see [Connecting](#connecting)), because it runs the system `ssh` once for each Host. `hh` runs nothing else on a Host, and the reasons are in [ADR 0020](adr/0020-exec-runs-the-system-ssh-on-every-matching-host.md).

```sh
hh exec web -- uptime                # run on every Host the Query matches, at once
hh exec web --dry-run -- uname -r    # print one ssh line per Host and run nothing
hh exec -j web -- uname -r           # one report: Hosts that printed the same, together
hh exec admin@web -- id              # connect as "admin"
```

Nothing asks before it runs, on a terminal or not. When you are not sure which Hosts a Query matches, run it with `--dry-run` first ([Previewing](#previewing)).

### From the Picker (F4)

1. Open `hh` and type the Query until the Host list shows the Hosts you mean. The Query is what is handed over, not the Selection, so every Host in the list is in the Exec.
2. Press F4. The Picker closes and your prompt comes back with `hh exec web prod -- ` typed in and the caret after the space. This needs the [shell integration](#shell-integration); without it the line is printed to stdout, with a note about `hh init` on stderr. `hh exec` cannot be given a Term that starts with `-` (`--` starts the Remote command, `--dry-run` or `-m` is a flag), so for a Query with one F4 says so on stderr, exits 1 and hands over nothing; F3 can, as it puts a `--` before the Terms. The same goes for a first Term like `alice@example.internal`: `hh exec` reads it as the ssh user `alice` and the Query `example.internal`, where the Picker searched it as typed, so the Hosts would differ.
3. Type the Remote command after it. To change how it runs, edit the line first: add `--dry-run` to see the ssh lines, `-j` for a report, `--timeout 30s` to bound each Host.
4. Press Enter. The command runs at once on every Host in the list, with no question first. If you are not sure which Hosts the Query matches, add `--dry-run` ([Previewing](#previewing)).

F4 does nothing while the Query is empty, so it never hands over a line that would match every Host. It hands over only the Query: a `user@` prefix, `--addr` and ssh arguments are dropped. Keys are in [Picker keys](#picker-keys) and [ui.md](ui.md#keys).

### Syntax

```
hh exec [flags] <terms...> -- <remote command...>
```

- The **Terms** are the words before the first `--`. They are the Query of `hh search`: Filter terms, Negation and free terms mean the same (`hh exec web '!web-02' -- uptime`). A Term of four or more characters tolerates a typo, so check what a Query matches with `hh search <terms>` or [`--dry-run`](#previewing) first. A Query that does not mean what it looks like (a double negation, an unknown Filter key) is reported on stderr, as `hh search` does.
- The **Remote command** is every word after `--`, each its own argument. `--` is required because it is the only way `exec` can tell where the Query ends. Flags go before it.
- `user@` on the first Term connects as that user, as in Connect: `hh exec admin@web -- id`. A user name has no `!`, `=` or `:` in it, so `!db@web` (Negation) and `owner=bob@example.com` (a Filter) are Terms and not users.
- These are usage errors (exit 2), so that a stray `hh exec -- reboot` never means every Host:

  ```
  hh: exec: missing --; write hh exec <terms...> -- <remote command...>
  hh: exec: no Terms before --; a Query is required
  hh: exec: nothing after --; a Remote command is required
  hh: exec: the Query has no complete Term (blank, a field with no value, a lone "!"); it would match every Host
  hh: exec: unknown flag "-x" (a Term never starts with "-"; Negation is "!")
  ```

  A Query with no complete Term (`""`, `name:`, `!`) matches every Host in `hh search`, so `exec` refuses it (a `!!` term is only warned about, as in `hh search`); a complete Term beside an incomplete one is fine. A Query that matches nothing prints `hh: no match` and exits 3, as `hh search` does.

**Quoting.** `hh` does not quote the Remote command. ssh joins its words with spaces and the shell on the Host parses the result, so a pipe, a redirect, `;`, `&&`, a glob or a variable that you want the Host to handle must reach ssh as one word that your own shell leaves alone:

```sh
hh exec web --dry-run -- 'ps aux | grep -c nginx'    # the pipe runs on each Host
hh exec web --dry-run -- ps aux '|' grep -c nginx    # the same command, quoted word by word
hh exec web -- ps aux | grep -c nginx                # not this: your shell pipes hh's output into grep
```

`--dry-run` prints the ssh line, so you can see where the quotes land. Quotes inside the Remote command are lost on the way, as with any ssh: `sh -c 'echo a; echo b'` reaches the Host as `sh -c echo a; echo b`. Write `-- 'echo a; echo b'`, or put the whole line in one word with its own quotes: `-- "sh -c 'echo a; echo b'"`. A Remote command that starts with `-` is never read by ssh as one of its own options, because `hh` puts `--` before the target in the ssh line.

### Flags

Flags go before the `--`, among the Terms or ahead of them. A long flag that takes a value also accepts it after an equals sign: `--timeout=30s`. Short flags combine as in getopt: `-jq` is `-j -q`, and `-tq` is `-t -q`. A short flag that takes a value (`-m`, `-o`) ends the cluster, and its value is the next word or the rest of the word: `-jm 10` and `-jm10` are both `-j -m 10`, and `-qo Port=2222` is `-q -o Port=2222`. A letter that is not a flag is a usage error that names it.

| Flag | Meaning |
| --- | --- |
| `-m N`, `--max-jobs N` | The most Hosts running at once; the next starts when one ends, and a Host holds its slot while it is resolved. Default 100. |
| `-g`, `--group` | [Group output](#output): a heading when output switches Host. |
| `-j`, `--join` | [Joined output](#output): one report that groups the Hosts that ended alike. Not with `-g`. |
| `-1`, `--one-per-line` | With `-j`: keep a group's Hosts as a list, one to a line, on a terminal too (it is columns there), as `ls -1`. |
| `-d`, `--diff` | With `-j`: show each group's stdout as a diff against the biggest group's. Off unless given. |
| `-t`, `--trim` | Show each Host as the shortest prefix of its name that no other Host in the run shares. |
| `-a`, `--anonymous` | Print each line without its `[label] `. Line mode only: with `-g` or `-j` it is a usage error. |
| `-q`, `--quiet` | Run ssh in quiet mode (`ssh -q`): no `Warning: Permanently added ... to the list of known hosts.` lines. It hides ssh's error text too. See [ssh options](#ssh-options). |
| `-o key=val`, `--option key=val` | An ssh option, passed as `-o key=val`. Repeatable. See [ssh options](#ssh-options). |
| `--timeout DUR` | End a Host that is still running `DUR` after its ssh started (`30s`, `2m`). Off unless given. |
| `--probe` | Probe the ssh config for every Host name, as `hh` did before the default changed. By default a name that a `Match host <patterns> exec <command>` line of your ssh config covers is reached by name without a probe: the probe would run that command for every Host. Use `--probe` when a Host is `unreachable` and should have been reached at its Address (its `exec` fails, so ssh would not apply the block). See [Probing the ssh config](#probing-the-ssh-config). |
| `--retries N` | Start ssh again, up to `N` more times, on a Host where it exited 255 or could not be started. Default 3; `0` turns retries off. See [Retries](#retries). |
| `--retry-delay DUR` | The wait before the first retry (`500ms`, `2s`). It doubles with each retry and is scaled randomly by 0.5 to 1.5. Default `1s`. |
| `--fail-fast` | After a Host fails, start no more Hosts. See [Stopping at the first failure](#stopping-at-the-first-failure). |
| `--dry-run` | Print the ssh line for each Host and run nothing. See [Previewing](#previewing). |
| `--addr KIND\|ADDRESS` | Choose the address as Connect does: `internal`, `external` or `name`. A Host that has none of that kind is unreachable and the others still run. A literal address is for one Host: with a Query that matches several it is a usage error, because every Host would be reached at the one address. The value is never empty and never starts with `-` (an unset `$ADDR` or the next flag would be taken for it): that is a usage error too, as it is for `-o`. |
| `--config FILE` | Use another config file. |

### ssh options

`-o key=val` is the way to give ssh an option, and it can be repeated; `-q` is the one ssh option with a flag of its own. The ones `hh` has no flag for are `-o` too: `-o IdentityFile=PATH` for ssh's `-i`, `-o Port=2222` for `-p` and `-o User=admin` for `-l` (`-l` already means `--long` in `hh search`).

`hh` starts each ssh with `-o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none` and with stdin on `/dev/null`, so a password, a passphrase or a new-host-key question fails at once instead of fifty children asking at the same time. The last two (`RemoteCommand` needs OpenSSH 7.6 or later) keep your `~/.ssh/config` from changing the session: a `RequestTTY force` there would give the command a terminal (its stderr would merge into stdout), and a `RemoteCommand` there would make ssh refuse the command `hh` gives it. A `-o` of yours for the same key replaces the default, whatever its case: `-o ConnectTimeout=30` leaves out `-o ConnectTimeout=10`. A command-line option beats your `~/.ssh/config`, so `exec` also overrides a longer `ConnectTimeout` there with 10 seconds unless you pass one. A user typed with the Query (`hh exec alice@web -o User=bob -- id`) always wins over a `-o User`, as it does in `hh alice@web`: the command runs as `alice`. See [Troubleshooting](troubleshooting.md#hh-exec).

```
$ hh exec web-01 --dry-run -o StrictHostKeyChecking=accept-new -o ConnectTimeout=5 -- uptime
ssh -o BatchMode=yes -o RequestTTY=no -o RemoteCommand=none -o StrictHostKeyChecking=accept-new -o ConnectTimeout=5 -- web-01.example.internal uptime
```

`-q` (`--quiet`) puts ssh's own `-q` first in the line, so ssh leaves out its warnings and diagnostics. The one you will see most is `Warning: Permanently added 'web-01.example.internal' (ECDSA) to the list of known hosts.`, which every Host prints on its first run with `-o StrictHostKeyChecking=accept-new`. `-q` hides ssh's error text as well: a Host that cannot be reached is still `unreachable` (ssh exits 255), but without the `ssh: connect to host ...: Connection refused` line that says why, so leave it off while you are looking for a failure. It does not touch `hh`'s own lines: the summary and the Query warnings stay.

```
$ hh exec web-01 --dry-run -q -o StrictHostKeyChecking=accept-new -- uptime
ssh -q -o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none -o StrictHostKeyChecking=accept-new -- web-01.example.internal uptime
```

### Output

Each Host's output is shown under its **Exec label**: the Host's name, or its trimmed form under `-t`. Remote stdout goes to `hh`'s stdout and remote stderr to `hh`'s stderr, so `hh exec web -- uname -r | grep 1009` sees only what the Hosts printed on stdout. `hh`'s own lines (the Query warnings and the summary) go to stderr.

**Host output is shown as it is.** Control characters and escape sequences a Host prints (a progress bar's `\r`, a clear-screen) reach your terminal unchanged, as they do in ssh itself, so a `\r` can overwrite a label and a Host could draw a fake `==> label <==` line. `hh` does not filter them, so that colour passes through; pipe to `cat -v` to see them, or use `-j`, which shows the start of each stream indented.

**Colour** follows the terminal, as sshp's does. The label (or the group heading) is cyan, what a Host printed on stdout is green and on stderr red, and counts are magenta. In the summary the count of successes is green when every Host succeeded and red when not, and each failure line names its Host in cyan and the reason in red. In Joined output a group's Result is green for `exit 0` and red for any other, its stdout is green and its `stderr:` red; the bars of the index are magenta, and what `hh` itself adds (`(no output)`, `(+4 lines)`, and in a diff the line that says what it is against, the lines kept for context and `… 2 unchanged lines`) is dim, so it is told from what a Host printed. Stdout and stderr are judged on their own, so with stdout piped to a file and stderr on a terminal only what goes to stderr is coloured, and a pipe or a file never has colour. `NO_COLOR` (any value that is not empty) turns it off; `CLICOLOR_FORCE=1` keeps it through a pipe, as in `hh exec web -- uname -r | less -R`. The ssh lines of `--dry-run` are never coloured, because they are there to be pasted. There is no `--color` flag. The help pages (`hh --help`, `hh exec --help`) are coloured by the same rule, in two tones: the banner's art is magenta and the text beside it dim, a heading is bold yellow, what you pick from a list (a flag, a command, an environment variable) is green, and so is the exit code 0, while any other exit code is red, and what you run or open (a usage line, an example's command, the documentation URL) is cyan; inside a sentence a flag, a command, a path or a quoted value is blue. `hh version` and error messages are never coloured. A Remote command's own colour codes are passed on as they are, and one that resets the colour also ends `hh`'s for the rest of that line.

**Line mode** (the default) prints `[label] line` as each line arrives, so the order is the order the Hosts answer. A line from one Host is never mixed into another's, a last line with no newline is still printed, and nothing is truncated. For that, `hh` holds a line in memory until its newline arrives (or its Host ends), except that a line of more than 1 MiB is printed in pieces of that size, each with its own label, so a Host that prints a great deal with no newline in it cannot grow `hh` without limit. Joined output keeps only a digest and the first 8 KiB of each stream.

```
$ hh exec web -- uname -r
[web-01.example.internal] 6.8.0-1014-gcp
[web-02.example.internal] 6.8.0-1014-gcp
[web-03.example.internal] 6.8.0-1014-gcp
[web-04.example.internal] 6.8.0-1009-gcp
hh: 4 Hosts, 4 succeeded
```

**Group mode** (`-g`) prints a heading, `==> label <==`, on stdout whenever output switches to another Host, and then the lines. A Host's stdout and stderr lines sit under one heading, each still on its own stream. There is no blank line between groups. A line longer than 1 MiB (a Host that prints without ending a line) is shown in pieces of that size. Hosts that print at the same time alternate, and each switch prints a heading again; `-m 1` runs the Hosts one by one, so each gets one heading.

```
$ hh exec -g -t web -- df -h /
==> web-01 <==
Filesystem      Size  Used Avail Use% Mounted on
/dev/sda1        49G   18G   31G  37% /
==> web-02 <==
Filesystem      Size  Used Avail Use% Mounted on
/dev/sda1        49G   18G   31G  37% /
==> web-03 <==
Filesystem      Size  Used Avail Use% Mounted on
/dev/sda1        49G   18G   31G  37% /
==> web-04 <==
Filesystem      Size  Used Avail Use% Mounted on
/dev/sda1        49G   44G  4.9G  90% /
hh: 4 Hosts, 4 succeeded
```

**Joined output** (`-j`) waits until every Host has ended and then prints one report on stdout. Hosts are in the same group when their Result is the same: the kind of Result, the exit status, the full stdout and the full stderr, captured apart. The report is:

1. A count line.
2. An **index**, a row for each group: how many Hosts, a bar of `█` for their share of the run (ten wide, never less than one), the status, and the first line of what they printed (stdout, or stderr when there is no stdout, or `(no output)`) followed by `(+N lines)` when more follows it. The line is cut with `…` to the width of the terminal, and to 80 columns when stdout is not a terminal. With many groups it is the part to read first.
3. The groups, **largest first**. Groups of the same size come in the order of their first Host in the Host list (the order `hh search` prints), so the same Results always give the same report, and the odd Hosts, which are usually what you ran it for, are the last thing above your prompt. Each group has its Hosts, each named once, how many of the run they are and the Result, followed by the group's stdout indented two spaces and, if there is any, `stderr:` and its stderr.

```
$ hh exec -j web -- uname -r
4 Hosts, 2 distinct Results

  3  ████████    exit 0  6.8.0-1014-gcp
  1  ███         exit 0  6.8.0-1009-gcp

web-01.example.internal web-02.example.internal web-03.example.internal (3 of 4), exit 0
  6.8.0-1014-gcp

web-04.example.internal (1 of 4), exit 0
  6.8.0-1009-gcp
hh: 4 Hosts, 4 succeeded
```

**The Hosts of a group** depend on where stdout goes. On a terminal they are in columns, filled down and then across as `ls` does, as many as fit; a group whose names and `(k of N), status` fit on one line stays on one line, as above, and a group of one Host always does. This is the same run with six Hosts, in an 80-column terminal:

```
$ hh exec -j web -- uname -r
6 Hosts, 2 distinct Results

  5  ████████    exit 0  6.8.0-1014-gcp
  1  ██          exit 0  6.8.0-1009-gcp

web-01.example.internal  web-03.example.internal  web-05.example.internal
web-02.example.internal  web-04.example.internal
(5 of 6), exit 0
  6.8.0-1014-gcp

web-06.example.internal (1 of 6), exit 0
  6.8.0-1009-gcp
hh: 6 Hosts, 6 succeeded
```

When stdout is a pipe or a file the Hosts are one to a line, with `(k of N), status` on the line after the last (a group of one Host stays on one line), so that `grep`, `sort` and `wc -l` see one name to a line. `--one-per-line` asks for that on a terminal too. Neither depends on `-t`: it only makes the names shorter, which fits more columns.

**`--diff`** shows how each group differs from the biggest one, for output of several lines (a config file, a package list) where the groups differ in a line or two. The biggest group is shown whole, and every other group whose stdout differs from it is a diff against it: a dim line that says what it is against, the lines that differ (`-` red for a line only the biggest group has, `+` green for one only this group has), one line of context around each, and `… N unchanged lines` for a longer run that is the same. The stderr and the status of a group are shown as always. There is no diff when the biggest group's stdout is a single line, for a group that printed nothing on stdout, for a group whose stdout is the same as the biggest group's (it differs in its status or stderr), or for output that was cut at the cap, that does not end in a newline or that is too long to compare: those are shown whole.

```
$ hh exec -j --diff web -t -- cat /etc/nginx/conf.d/limits.conf
6 Hosts, 3 distinct Results

  4  ███████     exit 0  worker_processes auto; (+4 lines)
  1  ██          exit 0  worker_processes auto; (+4 lines)
  1  ██          exit 1  cat: /etc/nginx/conf.d/limits.conf: No such file or di…

web-01 web-02 web-03 web-04 (4 of 6), exit 0
  worker_processes auto;
  worker_connections 1024;
  keepalive_timeout 65;
  gzip on;
  gzip_types text/plain;

web-05 (1 of 6), exit 0
  compared with the biggest group (4 Hosts):
    worker_processes auto;
  - worker_connections 1024;
  + worker_connections 2048;
    keepalive_timeout 65;
    … 2 unchanged lines

web-06 (1 of 6), exit 1
  stderr:
  cat: /etc/nginx/conf.d/limits.conf: No such file or directory
hh: 6 Hosts, 5 succeeded, 1 failed
```

**The summary** of a joined run differs by where stdout goes. With the report on a terminal, the Hosts that failed are in it, each group with its status and its stderr, so the summary only counts them (`5 succeeded, 1 failed`, as above) and does not list them again. A Host that never ran, because it has no Address or ssh could not be started, has no output to show and a status of only `unreachable`, so its line stays, with the reason. With stdout redirected to a file or a pipe the report is not on the screen, so the summary lists every Host that failed, as it does in the other modes:

```
$ hh exec -j web -t -- cat /etc/nginx/conf.d/limits.conf > report.txt
hh: 6 Hosts, 5 succeeded
web-06: exited 1
```

A Host that could not be reached or that timed out is never in a group with Hosts that ran, and its group says so instead of an exit status:

```
$ hh exec -j -t --timeout 2s example -- systemctl is-active nginx
6 Hosts, 4 distinct Results

  3  █████       exit 0              active
  1  ██          unreachable         ssh: connect to host 192.0.2.21 port 22: Connection timed out
  1  ██          timed out after 2s  (no output)
  1  ██          exit 3              inactive

web-01 web-02 web-03 (3 of 6), exit 0
  active

db-01 (1 of 6), unreachable
  stderr:
  ssh: connect to host 192.0.2.21 port 22: Connection timed out

db-02 (1 of 6), timed out after 2s

web-04 (1 of 6), exit 3
  inactive
hh: 6 Hosts, 3 succeeded, 3 failed
```

- An unreachable group's header is only `unreachable`. The reason (a Host with no Address says `unreachable: host web-01.example.internal has no internal address`, for example) is in the summary on stderr. What ssh itself printed is part of the Host's output, so it is under `stderr:`, and because it usually names the address, Hosts that could not be reached usually each form a group of their own.
- Only the first 8 KiB of each stream of a group is shown, cut at the end of a line and followed by `... [truncated, N more bytes]`. The cap is for display only: Hosts are grouped on everything they printed, so two Hosts whose output differs only past the cap are in two groups that show the same text.
- A stream that does not end in a newline is followed by `\ No newline at end of output`, because `done` and `done` plus a newline are different Results.
- A Host that printed nothing has a header and no lines. A Host with no Address ran nothing, so it is an unreachable group with no output.

**Labels.** `-t` shows each Host as the shortest prefix of its name, cut at a dot, that no other Host in the run shares: `web-01.example.internal` becomes `web-01`. A name that is another Host's name or begins with it (`web-01` and `web-01.example.internal`), a name that appears twice and an IP address keep their whole name. Two Hosts can have one name (it is the Cache that decides, see `merge`); each of them is shown as `name#1`, `name#2` and so on in the order of the Hosts, with or without `-t`, so a label in the summary or the header of a Joined output group names one Host. It applies to the line prefix, the group heading, the Hosts of a Joined output group and the summary, and changes nothing else: ssh still gets the whole name, and a reason such as `host web-01.example.internal has no internal address` keeps it. `-a` hides the label in line mode, so one Host's output can be used as plain text; the summary still names the Hosts that failed. `-a` with `-t` is allowed; `-a` with `-g` or `-j` is a usage error that names both flags.

```
$ hh exec -a web-01 -- systemctl is-active nginx
active
hh: 1 Host, 1 succeeded
```

### Previewing

Nothing asks before `hh exec` runs: the Remote command goes to every Host the Query matches the moment you press Enter, whether or not there is a terminal. A mistyped Query can match more Hosts than you meant. A Term of four or more characters tolerates a typo when no Host matches exactly, and a `!` Query matches almost everything. When you are not sure, run the same line with `--dry-run`. It prints the ssh line for each Host, so you see which Hosts the Query reaches and how the Remote command is quoted, and runs nothing:

```
$ hh exec web --dry-run -- 'systemctl restart nginx'
ssh -o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none -- web-01.example.internal 'systemctl restart nginx'
ssh -o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none -- web-02.example.internal 'systemctl restart nginx'
ssh -o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none -- web-03.example.internal 'systemctl restart nginx'
ssh -o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none -- web-04.example.internal 'systemctl restart nginx'
```

Then run it again without `--dry-run`. `hh search <terms>` lists the same Hosts by name.

### Results and exit codes

Every Host ends with one Result: it succeeded; its Remote command exited with a status (`exited 3`); it was unreachable; it timed out (`timed out after 2s`); or it was interrupted. **Unreachable** means the Host has no Address (of the kind `--addr` asked for), `ssh` could not be started, or the process exited 255. ssh uses 255 for its own failures, and a Remote command can also exit 255, and the two cannot be told apart, so a Remote command that exits 255 is reported as unreachable too.

After every run, in every output mode, `hh` prints a summary on stderr: how many Hosts there were and how many succeeded, then one line for each Host that did not and why, in Host list order. With one Host it reads `1 Host`.

```
$ hh exec -t --timeout 2s example -- systemctl is-active nginx
[db-01] ssh: connect to host 192.0.2.21 port 22: Connection timed out
[web-01] active
[web-02] active
[web-03] active
[web-04] inactive
hh: 6 Hosts, 3 succeeded
db-01: unreachable
db-02: timed out after 2s
web-04: exited 3
```

`hh exec` exits:

| Code | When |
| --- | --- |
| 0 | every Host succeeded |
| 6 | any Host did not succeed: its command exited non-zero, it was unreachable or it timed out. `--dry-run` also exits 6 when a Host has no Address, because a real run would fail for it. |
| 3 | no Host matched |
| 2 | usage error |
| 1 | stdout or stderr was closed, or any other error |
| 130 | interrupted |

`--timeout DUR` is measured for each Host from when its ssh starts, not from when the run starts. A Host that is still running then is killed and has the Result `timed out`, with the output it had printed. A local process that holds a finished ssh's output open (a `ProxyCommand`, a `ControlPersist` master) is let go once that output has had nothing to read for about 3 seconds after ssh ends. A reader that is slow to take `hh`'s own output (a pager) is never let go: `hh` waits for it, nothing is dropped, and meanwhile each Host's ssh blocks writing. A remote background job that keeps the session's output open keeps ssh running, and so keeps that Host's slot until `--timeout`: redirect its output (see [Troubleshooting](troubleshooting.md#hh-exec)).

### Probing the ssh config

To honour a block of your ssh config that is specific to a Host, `hh` runs `ssh -G <name>` for each Host, and connects by name when the output shows a block for it (otherwise at the Host's Address). If your config has a `Match host <patterns> exec <command>` line, that probe runs the command once for each Host, which can cost most of the run's CPU on a large fleet.

So a name that such a line covers is not probed: `hh` assumes the block applies and connects by name. The line must have exactly one `host` and at least one `exec` and no other criterion, and the name must be a dotted name. With any other config, `hh` probes as before.

The assumption is wrong for a Host whose command fails: ssh would not apply the block, and the probe would have used the Host's Address. When a Host that was reached by name this way is `unreachable`, the summary says so and names `--probe`. Run the command again with `--probe` to probe every name.

`hh` reads `~/.ssh/config` and `/etc/ssh/ssh_config` to decide this. `HH_SSH_CONFIG_FILES` names other files instead, as a list of paths separated as in `PATH`. It changes only what `hh` reads: ssh itself still reads its usual files. It exists so tests can run against a fixed config, and you rarely need it.

### Retries

`--retries N` runs ssh again on a Host when it exited 255 or could not be started, up to `N` more times. Nothing else is retried: a Remote command that exits with another status ran, and so did one that timed out, so a timeout is final. The wait before a retry starts at `--retry-delay` (default `1s`), doubles with each retry and is scaled randomly by 0.5 to 1.5, so Hosts that failed together do not retry together. A retrying Host keeps its slot, so with `-m 1` no other Host starts between its Attempts. `--timeout` counts each Attempt from when its ssh starts.

Every output mode announces a retry on stderr: `[web-01] retrying (2/3): ssh exited 255`. Line and group modes keep what the earlier Attempts printed; `--join` keeps only the last Attempt's output. The summary gives the Attempt count of a Host that was retried: `web-01: unreachable (3 attempts)`, or `web-01: succeeded after 2 attempts`.

> **Warning.** ssh exits 255 for its own failures, but a Remote command can exit 255 too, and the two cannot be told apart. A Host whose command ran and exited 255 is run again, and so is a Host whose connection dropped after the command had started. `--retries` is 3 unless you say otherwise, so a command that is unsafe to run twice (an append to a file, a migration, a counter increment) needs `--retries 0`.

### Stopping at the first failure

`--fail-fast` starts no further Host once a Host has failed (a timeout counts, and with `--retries` the Host has used up its retries first). Hosts already running finish. Hosts that were never started are `skipped`: they are listed in the summary and, with `-j`, after the groups, and never join a group. A skipped Host is not a failure by itself, so the exit code is 6 because of the Host that failed. Ctrl-C comes first: it exits 130 and the Hosts it stops are `interrupted`, not skipped. `--dry-run` ignores the flag.

```sh
hh exec -m 1 --fail-fast web -- sudo systemctl restart nginx   # a rolling restart that stops at the first failure
```

### Status report

Send `SIGUSR1` to a running `hh exec` (`kill -USR1 <pid>`), or press Ctrl-T in a terminal on macOS (SIGINFO), and it prints a report on stderr and carries on: how many Hosts are pending, running, finished and failed, then a line for each running Host with its Attempt number and how long it has run.

```
hh: status: 12 pending, 50 running, 38 finished (1 failed)
  web-01.example.internal: attempt 1, 4.2s
  ...
```

It works in every output mode and is most useful with `-j`, which prints nothing until every Host has ended. There is no flag. Colour follows stderr, as for the summary.

### Interrupting

Ctrl-C (and SIGTERM or SIGHUP) stops the run cleanly. `hh` starts no more Hosts, sends SIGTERM to each running ssh's process group and, if one is still running after about 3 seconds, SIGKILL; it waits for them, so nothing is left running on your machine. It then prints what finished, lists every Host that did not as `interrupted` and exits 130. A signal while `hh` is still looking up the Hosts (`ssh -G`, see `probe_ssh_config`) stops those lookups, and what they started, and runs nothing; so does one during `--dry-run`. A signal that comes after every ssh has exited, while `hh` is still reading what a process they started (a ProxyCommand, a background job) prints, signals that process's group too, and the exit is 130 whenever a signal came during the run. In Joined output, the report is still printed, with an `interrupted` group. Another signal while it waits kills the children at once, and also gives up, after half a second, on output that a reader has stopped taking, so `hh` can exit; a run whose output was given up on this way exits 130 even though every Host finished. A process in an ssh group that ignores SIGTERM is waited for, and killed, after its ssh has exited.

```
$ hh exec web -m 2 -- logrotate -f /etc/logrotate.conf
[web-02.example.internal] rotating...
[web-01.example.internal] rotated 3 files
[web-03.example.internal] rotating...
hh: 4 Hosts, 1 succeeded
web-02.example.internal: interrupted
web-03.example.internal: interrupted
web-04.example.internal: interrupted
```

That is the output after Ctrl-C was pressed while web-02 and web-03 were still running; web-04 had not started. Killing ssh does not promise that a command already running on a Host stopped there.

If the program reading `hh`'s stdout goes away (`hh exec ... | head -1`), the run stops the same way, `hh` prints `hh: exec: stdout is closed; stopped the run` on stderr and exits 1. The same goes for stderr (`2>&1 | head -1`), with `stderr` in the message, and at any point of the run: a Query warning or a `--dry-run` line written to a closed stderr is an exit 1 too. Ctrl-C comes first: in a pipeline it ends the reader as well, so when Ctrl-C interrupted a Host the exit is 130 and the summary is printed, whether or not stdout has closed since. Ctrl-Z is not handled: the ssh children keep running while `hh` is suspended.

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
- `hh` runs ssh with an FQDN or IP and nothing else: no `-l` and no `-p`, so the user and port come from your ssh config. (`hh admin@web` still connects as `admin`.) `hh` also runs `ssh -G` to see whether your ssh config has a block for the host. If it does, `hh` connects by plain name. A probe that has not ended after 10 seconds (a `Match exec` command that hangs) is stopped; `hh exec` then reports that Host as unreachable and runs the others. Disable the probe with `probe_ssh_config = false`.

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
| 1 | Error, missing or invalid config, the picker was cancelled, or `hh exec` lost its stdout or stderr |
| 2 | Usage error |
| 3 | No match |
| 4 | Several matches and no terminal to choose on |
| 5 | `hh sync` finished but a Scope failed |
| 6 | `hh exec` ran, but at least one Host did not succeed (a Host skipped by `--fail-fast` is not a failure, but a Host failed before it): its Remote command exited with a status other than 0 or 255, it timed out (`--timeout`), or it was unreachable (the Host has no Address, or the process exited 255; ssh uses 255 for its own failures, and a Remote command that exits 255 cannot be told from that, so it is reported as unreachable too). `hh exec --dry-run` exits 6 too when a Host has no Address |
| 130 | Interrupted: while waiting for another sync, or by Ctrl-C during `hh exec` |
