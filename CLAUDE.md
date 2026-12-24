## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues (`tspotts/helium-hellbender`) via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Communication

Respond in ISO 24495-1:2023 plain language in chat replies. Keep all technical detail; cut padding.

## Build and test

- `just check` runs `go vet`, `go test -count=1 ./...`, `gofmt -l`, `golangci-lint` and `shellcheck`. Always use `-count=1`: the e2e tests build the binary, and Go's test cache cannot see source changes.
- CI (GitHub Actions: lint, and tests on macOS and Ubuntu) is enabled and runs on every PR. Still run `just check` and `just cross` before pushing; the `pre-push` hook from `just hooks` does both.
- The e2e tests build the binary with `-tags hhtest`, which enables the test-only `HH_GCP_ENDPOINT`, `HH_EXEC_KILL_AFTER` and `HH_EXEC_TERMINAL_WIDTH` overrides. The shipped binary is built without the tag and ignores them. Two more tags exist: `hhprofile` (the `HH_CPUPROFILE` hook) and `hhperf` (the Performance Baseline test, `just perf`).
- `just build` writes `./hh`. Config lives at `~/.config/hh/config.toml` (override with `--config` or `HH_CONFIG`).
- `just smoke /path/to/hh` runs `scripts/smoke-live.sh` against real GCP, Chef and inventory. It needs your credentials; CI runs the same script only against fakes (`e2e/smoke_live_test.go`, fakes in `e2e/testdata/smokebin`).

## Recording demos

Recording is slow and costly. Name what you want: `just demos "melt drip"` records just those gallery styles and tapes (tape names are the file names without `.tape`), whatever the stamps say, prints the rest as skipped, and fails on an unknown name.

- For a new or changed style or tape, always name the demos (`just demos "melt drip"`). Never run bare `just demos` or `just demos-all` for it: a fresh worktree has no stamps in `.cache/demos`, and the stamp hash includes the built `hh`, so any code change makes every image stale. Bare `just demos` there re-records about 60 demos.
- Afterwards run `git status` and restore anything unintended (`git restore <path>`), so the diff holds only the images you meant to change.

## Coding standards

See `CODING_STANDARDS.md`. Fixtures of external tools must be recordings or marked `UNVERIFIED`, and tests of commands we run must assert the argv we build.

## Shell notes (macOS)

- BSD `sed` rejects `\n` in `i`/`a` commands; use the editor tool or Python for multi-line edits.
- Quoted heredocs (`<<'EOF'`) take no escapes: write plain backticks, not `\``.
- Run `gh` from inside the repo (or pass `-R tspotts/helium-hellbender`); it infers the repo from git.
