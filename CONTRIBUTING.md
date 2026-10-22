# Contributing

1. Open or pick an issue. Triage labels are `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human` and `wontfix`.
2. Branch from `main` with a topic name such as `docs/...` or `ci/...`, and use conventional commit prefixes (`feat:`, `fix:`, `docs:`, `ci:`).
3. Write the failing test first, then the fix.
4. Run `make check`. It runs `go vet`, `go test -count=1 ./...` and `shellcheck`. Always use `-count=1`: the e2e tests build the binary, and Go's test cache cannot see source changes.
5. Open a PR. CI is currently disabled (see `CLAUDE.md`), so run `make check` and `make cross` locally and say "verified locally via `make check`" in the PR body.

House rules, from [CODING_STANDARDS.md](CODING_STANDARDS.md):

- Use the terms in [GLOSSARY.md](GLOSSARY.md) (Host, Source, Scope, Sync, Cache, Stale) and avoid the words it says to avoid.
- Test external behaviour at the outermost edge: a fake HTTP server for GCP, and fake `knife`, `ssh` and `gcloud` on `PATH`.
- Tests of commands we run must assert the argv we build.
- Fixtures of external tools are recordings, or marked `UNVERIFIED`.
- Test-only hooks live behind the `hhtest` build tag, never in the shipped binary.

`make smoke HH=/path/to/hh` runs `scripts/smoke-live.sh` against real GCP, Chef and inventory. It needs your credentials and is opt-in; CI normally runs the same script only against fakes.

Design decisions are recorded in [docs/adr/](docs/adr/).
