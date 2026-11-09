## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues (`tspotts/helium-hellbender`) via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Build and test

- `make check` runs `go vet`, `go test -count=1 ./...`, `gofmt -l`, `golangci-lint` and `shellcheck`. Always use `-count=1`: the e2e tests build the binary, and Go's test cache cannot see source changes.
- CI (GitHub Actions: lint, and tests on macOS and Ubuntu) is enabled and runs on every PR. Still run `make check` and `make cross` before pushing; the `pre-push` hook from `make hooks` does both.
- The e2e tests build the binary with `-tags hhtest`, which enables the test-only `HH_GCP_ENDPOINT` override. The shipped binary is built without the tag and ignores it. Two more tags exist: `hhprofile` (the `HH_CPUPROFILE` hook) and `hhperf` (the Performance Baseline test, `make perf`).
- `make build` writes `./hh`. Config lives at `~/.config/hh/config.toml` (override with `--config` or `HH_CONFIG`).
- `make smoke HH=/path/to/hh` runs `scripts/smoke-live.sh` against real GCP, Chef and inventory. It needs your credentials; CI runs the same script only against fakes (`e2e/smoke_live_test.go`, fakes in `e2e/testdata/smokebin`).

## Coding standards

See `CODING_STANDARDS.md`. Fixtures of external tools must be recordings or marked `UNVERIFIED`, and tests of commands we run must assert the argv we build.

## Shell notes (macOS)

- BSD `sed` rejects `\n` in `i`/`a` commands; use the editor tool or Python for multi-line edits.
- Quoted heredocs (`<<'EOF'`) take no escapes: write plain backticks, not `\``.
- Run `gh` from inside the repo (or pass `-R tspotts/helium-hellbender`); it infers the repo from git.
