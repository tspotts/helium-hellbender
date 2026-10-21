# Hand-written shell completion, no CLI framework

`hh` needs shell Completion for zsh and bash. We print hand-written scripts from `hh completion <shell>` and serve dynamic candidates from a hidden command that reads only the Cache, rather than adopting cobra, which generates both. Cobra would mean rewriting the argument parsing in `internal/cli`, and it handles the bare `hh [query]` form (a free-text Query with no subcommand), the `--` passthrough to ssh and our exit codes and usage text awkwardly. The scripts for four commands and a handful of flags are small.

## Consequences

Each new subcommand or flag must also be added to the completion scripts. Revisit cobra if the CLI grows many more subcommands.
