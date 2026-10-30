## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues (`tspotts/helium-hellbender`) via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Build and test

- `make check` runs `go vet`, `go test -count=1 ./...`, `gofmt -l`, `golangci-lint` and `shellcheck`. Always use `-count=1`: the e2e tests build the binary, and Go's test cache cannot see source changes.
- The e2e tests build the binary with `-tags hhtest`, which enables the test-only `HH_GCP_ENDPOINT` override. The shipped binary is built without the tag and ignores it. Two more tags exist: `hhprofile` (the `HH_CPUPROFILE` hook) and `hhperf` (the Performance Baseline test, `make perf`).
- `make build` writes `./hh`. Config lives at `~/.config/hh/config.toml` (override with `--config` or `HH_CONFIG`).
- `make smoke HH=/path/to/hh` runs `scripts/smoke-live.sh` against real GCP, Chef and inventory. It needs your credentials; CI runs the same script only against fakes (`e2e/smoke_live_test.go`, fakes in `e2e/testdata/smokebin`).

## CI is disabled (since 2026-10-21)

The GitHub Actions free-tier quota is used up, so the `CI` and `Release` workflows are disabled and nothing runs on push or PR. Text elsewhere that says "CI runs ..." (the README release line, `scripts/smoke-live.sh`) describes the normal state, not the current one. Do not wait on or cite CI status.

- Before pushing, `make check` and `make cross` must pass locally. `make hooks` installs a `pre-push` hook that first hands every push to `git lfs pre-push` (so `git-lfs` is required; `make hooks` fails without it), then runs both (skipped for markdown/`docs/`/`LICENSE`-only pushes; `--no-verify` bypasses it).
- PRs are still used. State "verified locally via `make check`" in the body instead of linking CI.
- Releases are cut locally with `goreleaser release --clean` (needs `GITHUB_TOKEN`); `--snapshot --skip=publish` is a dry run.
- To restore CI: `gh workflow enable CI` and `gh workflow enable Release`, then delete this section. The hook can stay.

## Coding standards

See `CODING_STANDARDS.md`. Fixtures of external tools must be recordings or marked `UNVERIFIED`, and tests of commands we run must assert the argv we build.

## Shell notes (macOS)

- BSD `sed` rejects `\n` in `i`/`a` commands; use the editor tool or Python for multi-line edits.
- Quoted heredocs (`<<'EOF'`) take no escapes: write plain backticks, not `\``.
- Run `gh` from inside the repo (or pass `-R tspotts/helium-hellbender`); it infers the repo from git.
