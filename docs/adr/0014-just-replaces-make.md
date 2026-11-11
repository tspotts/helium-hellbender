# just replaces make as the task runner

Status: Accepted

The repository's task runner is `just`, with a `justfile` at the root, instead of `make` with a `Makefile`. Every target kept its name (`build`, `vet`, `test`, `lint`, `check`, `cross`, `hooks`, `smoke`, `demos`, `demos-all`, `perf`, `perf-update`) and does the same work. CI never called `make`, but the e2e tests now run `just`, so the test job installs it (`extractions/setup-just`).

Decisions that are surprising without context:

- **Make variables became recipe arguments.** `make demos ONLY="melt drip"` is now `just demos "melt drip"`, `make smoke HH=/path/to/hh` is `just smoke /path/to/hh`, and `make build LDFLAGS=` is `just build ""`. `VHS` stays an environment variable (`VHS=other just demos`). Positional arguments are what `just` offers instead of `VAR=value` overrides, and they show up in `just --list`.
- **A new install for contributors.** `make` ships with macOS and Ubuntu; `just` does not (`brew install just`). We accepted that because `go build ./cmd/hh` still builds the binary with no task runner, and the pre-push hook and the e2e tests that run `just` need it anyway (CI installs it in the test job).
- **`just`, not Task.** Every target here is a one-line command or a guard in front of one, so a command runner fits. Task's strengths (a YAML file, dependency graphs, file-change tracking) are things this repository does not use.
- **Why switch at all.** Make's tab-only indentation, `$$` escaping and `.PHONY` list were the cost of a tool built to compile C. `just` has none of them and lists its recipes.
