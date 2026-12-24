# Hand-written shell completion, no CLI framework

Status: Accepted

`hh` needs shell Completion for zsh and bash. We print hand-written scripts from `hh completion <shell>` and offer only subcommands and flags, rather than adopting cobra, which generates both. Cobra would mean rewriting the argument parsing in `internal/cli`, and it handles the bare `hh [query]` form (a free-text Query with no subcommand), the `--` passthrough to ssh and our exit codes and usage text awkwardly. The scripts for ten commands (`sync`, `search`, `sources`, `sample`, `config check`, `clear-cache`, `completion`, `init`, `example-config` and `connect`) and a handful of flags are still small.

## Consequences

Each new subcommand or flag must also be added to the completion scripts. Revisit cobra if the CLI grows many more subcommands.

Completion once also offered Source and Host names from a hidden `hh __complete` command. We removed it so TAB shows only what the CLI defines, which makes the commands and flags easy to discover. The scripts are now static.

See also [ADR 0019](0019-f3-hands-the-query-to-the-shell.md): `hh init` is the tenth command and is listed in both scripts.

See also [ADR 0020](0020-exec-runs-the-system-ssh-on-every-matching-host.md): `hh exec` is the eleventh command and its flags are listed in both scripts.
