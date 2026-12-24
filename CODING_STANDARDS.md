# Coding standards

Rules `/code-review` checks the Standards axis against. Domain words come from `GLOSSARY.md`.

## Language

- Use GLOSSARY terms in identifiers, messages, comments and test names (Host, Source, Scope, Sync, Cache, Stale, Observation). Never use a term from a glossary entry's _Avoid_ list for that concept: write "background sync", not "background refresh".
- Sanctioned collisions, where an Avoid word is the Go idiom or an external name and renaming would hurt: `Model.Cursor` and `Model.Options` (Bubble Tea and Go naming), `syncTick` (a timer, not a Sync), `refresh()` (recomputing the matches, not a Sync), the Help box's own title "Keyboard shortcuts", "cache database" (the SQLite file, not the Cache) and `nameRank` (ordering inside one Source's names, not Source precedence). Anything else on an Avoid list is a defect.

## External tools and APIs

- A fixture of an external tool's or API's output is either a sanitized recording of the real thing, or it carries a `// UNVERIFIED: guessed shape` comment saying so. A guess presented as a recording is a defect.
- Tests of a command we run (`ssh`; `hh` runs nothing else except its own `sync --background`) assert the argv we build, not just the output we parse. A past bug shipped because only the output side of a command was tested. The same applies to the HTTP requests we build (the Chef search request is asserted in full).
- The repository is public. Fixtures, goldens, docs and examples use fake names only: `example.internal`, projects like `proj` or `example-project`, addresses in `192.0.2.0/24`. A real hostname, GCP project, Chef server or organisation, database user or dataset name never goes in, even in a recording; sanitize the recording first. `just check` runs `scripts/check-no-internal-names.sh` for the generic shapes, but it cannot know every name, so review the diff yourself.
- An unverified fact gets a recording spike before the work that depends on it is built. Do not build on a guess and fix the fixture later.

## Tests

- Test external behaviour: Sources in, Hosts out, the `ssh` command line out, exit codes, stdout and stderr. Internals stay free to change.
- Fake at the outermost edge: a fake HTTP server for GCP (including its token endpoint), for Relbase and for Chef (`internal/chef/fakechef`, a TLS server that verifies request signatures), a fake `ssh` on `PATH`, real INI fixture files.
- Run the real `ssh -G` in a suite of its own (`internal/connect`, `scratchSSH`), skipped when `ssh` is absent. A fake `ssh` cannot tell us how the real one reads a config.
- Merging is tested for order-independence: the same Observations in any order give the same Hosts (`TestMergeIsIndependentOfObservationOrder`).
- The lock is tested in `internal/lock` and again through the binary (`e2e/lock_test.go`): a foreground Sync waits for a held lock, a background Sync exits silently.
- Build behaviour red-green, one slice at a time. Commit the failing test before the implementation so the order is visible in history.
- Always run tests with `-count=1`. The e2e tests build the binary, and Go's test cache cannot see source changes, so a cached pass can be stale.
- A test must be able to fail. If removing the behaviour would leave it green, it is a defect.
- Golden files live in `testdata/golden/` beside the package, one file per case, which may hold several frames. The Picker's are text with ESC written as `␛` so diffs are reviewable (`internal/picker/golden_test.go`); `internal/characterization` has JSON ones. Each carries a header saying it is generated from our own code, not a recording of an external tool (a `# ...` line in text, a `_note` key in JSON), so the `UNVERIFIED` rule does not apply. Regenerate with the test's `-update` flag (`go test ./internal/picker -run Golden -update`) and review the diff. A change that claims to leave output alone must not touch them.

## Go style

<!-- Adapted from https://bitfieldconsulting.com/posts/crisp-code -->
<!-- Google Go Style Guide: https://google.github.io/styleguide/go/ (CC BY 3.0), linked, not copied -->

- Follow the [Google Go Style Guide](https://google.github.io/styleguide/go/): the Style Guide and Style Decisions bind, Best Practices is advisory and a review must not flag it. Where it conflicts with a rule in this file, this file wins. It applies to new and changed code; do not rewrite existing code to match it. `just lint` checks `gofmt` and the linters in `.golangci.yml` (`revive`, `staticcheck`, `errorlint`, `nakedret`); a finding is a defect to fix, not to suppress.
- A `//nolint` comment names the linter and gives a reason. Do not add one for a linter that is off (`errcheck` is).
- Overrides and exceptions:
  - Extract a helper at the third caller, not earlier (see below).
  - `internal/model` keeps its name, though the guide lists `model` as a package name to avoid.
- Tests report a mismatch with `t.Error`, so one run shows every failure. Use `t.Fatal` for an unexpected condition after which the rest of the test would be meaningless, and in table-driven subtests instead of `t.Error` plus `continue`.
- Use the names Go readers expect: `err` for every error variable (never `e` or `er`), `ctx` for a context, short receiver names. Do not shadow `err` to carry a different meaning.
- Do not carry patterns over from other languages (getters/setters, class-style hierarchies, exceptions via `panic`). Work with Go's structures: small interfaces, plain structs, returned errors.
- Code does what it looks like it does. No hidden side effects in a function whose name or signature does not suggest them.
- A function is as long as it needs to be. Do not split one only to make it shorter.
- Duplication is cheaper than the wrong abstraction. Extract a helper at the third caller, not the second. The per-concern registries under Structure are the exception: extend them from the first.

## Structure

- One registry per concern. Adding a Source type touches each concern's registry once, and a second `switch` on `src.Type` is a defect. The sanctioned places are `adapters` (`internal/syncer/adapter.go`, fetching), `typedKeys` (`internal/config`, which keys belong to which type), `SourceTypes` (`internal/config`, the Example config), `tileOrder` (`internal/merge`, Tile order) and the colour table (`internal/picker/view.go`, the Tile badge tints). The `switch s.Type` in `internal/config/config.go` that validates each type's keys stays.
- Keep shell scripts under `scripts/` clean under `shellcheck` and make them refuse to run without their opt-in variable (`HH_LIVE=1`, `HH_DEMOS=1`), with a test that they do.
- Do not ship test hooks in the production binary. Environment variables that only tests or profiling use belong behind a build tag: `hhtest` (`HH_GCP_ENDPOINT`, `HH_EXEC_KILL_AFTER` and `HH_EXEC_TERMINAL_WIDTH`), `hhprofile` (`HH_CPUPROFILE`) and `hhperf` (the Performance Baseline test). `just check` vets and lints all three and tests `hhtest` and `hhprofile`; `just perf` runs `hhperf`.
- A removed config key becomes an unknown-key error, with no migration and no ignored key (ADR 0011).

## Process

- Run `just check` and `just cross` before pushing. The `pre-push` hook from `just hooks` runs both; CI repeats them on every PR (see `CLAUDE.md`).
- An ADR in `docs/adr/` starts with a `Status:` line (Accepted, or Superseded by or Amends another ADR), and links the ADRs it changes both ways.
