# `hh search` prints names; the table is `--long`

Status: Accepted

`hh search` prints a Names list by default: one FQDN per line, with no header, no padding and no other column. The table of name, address and Sources that it used to print is the Long listing, behind `--long` (`-l`). `--json` is unchanged, and `--long` with `--json` is a usage error.

Decisions that are surprising without context:

- **The default changed, which breaks scripts.** Anything that parsed the old table (`awk '{print $2}'`, `tail -n +2`) now gets names only. We accepted that because `hh` has one user, and because the reason for the change is to make `hh search ... | xargs ...` work with no `cut` or `tail` in between. The alternative was to keep the table and add `--names`. It leaves the common pipe the awkward one, and a table that only a terminal reader wants as the default.
- **One switch, not per-column flags.** `--long` brings back exactly the old table, header included. Choosing columns is what `--json` with `jq` is for, so there is no `--no-header` or `--columns`.
- **The pipe is the contract.** stdout holds only the names. The "no match" line, query warnings and the Stale warning stay on stderr, and exit code 1 still means no match. There is no `-0`: an FQDN holds no whitespace.
- **Connect's "too many matches" list follows.** When `hh <query>` matches several Hosts and stdin is not a terminal, it prints the candidates and exits with `ExitMany`. That list is the Names list too, so both commands give the same pipe-friendly output; the count line stays on stderr.
