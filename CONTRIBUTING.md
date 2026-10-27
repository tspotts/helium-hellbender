# Contributing

1. Open or pick an issue. Triage labels are `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human` and `wontfix`.
2. Branch from `main` with a topic name such as `docs/...` or `ci/...`, and use conventional commit prefixes (`feat:`, `fix:`, `docs:`, `ci:`).
3. Write the failing test first, then the fix.
4. Run `make check`. It runs `go vet`, `go test -count=1 ./...`, `gofmt -l`, `golangci-lint` and `shellcheck`. `golangci-lint` must be v2.15 or newer and built with at least the Go in `go.mod`, or it refuses to load the module; its rules are in `.golangci.yml`. Always use `-count=1`: the e2e tests build the binary, and Go's test cache cannot see source changes.
5. Open a PR. CI is currently disabled (see `CLAUDE.md`), so run `make check` and `make cross` locally and say "verified locally via `make check`" in the PR body.

House rules, from [CODING_STANDARDS.md](CODING_STANDARDS.md):

- Use the terms in [GLOSSARY.md](GLOSSARY.md) (Host, Source, Scope, Sync, Cache, Stale) and avoid the words it says to avoid.
- Test external behaviour at the outermost edge: a fake HTTP server for GCP, for Relbase and for Chef (`internal/chef/fakechef`), and fake `ssh` and `gcloud` on `PATH`.
- Go code follows the [Google Go Style Guide](https://google.github.io/styleguide/go/) plus the overrides in `CODING_STANDARDS.md`.
- Tests of commands we run must assert the argv we build.
- Fixtures of external tools are recordings, or marked `UNVERIFIED`.
- Test-only hooks live behind the `hhtest` build tag, never in the shipped binary. The `HH_CPUPROFILE` profiling hook likewise lives behind `hhprofile`; `make check` vets and tests both tags.

`make smoke HH=/path/to/hh` runs `scripts/smoke-live.sh` against real GCP, Chef and inventory. It needs your credentials and is opt-in; CI normally runs the same script only against fakes.

Demo GIFs and PNGs under `docs/assets/` are in Git LFS: install [git-lfs](https://git-lfs.com) and run `git lfs install` once, or a clone shows pointer files. `make hooks` needs it, and the pre-push hook hands every push to LFS first.

`make demos` (manual; needs `vhs`, `ffmpeg` and `ttyd`) re-records every `docs/assets/demos/*.tape` into the GIF beside it, against an offline demo fleet: a throwaway home and config under `/tmp/hh-demo`, hosts generated from `scripts/demo/fleet.tsv`, a fake Chef server (`scripts/demo/chef`), a fake GCP API (`scripts/demo/gcp`) and a fake Relbase (`scripts/demo/relbase`) (so the demo `hh` is built with `-tags hhtest`, whose only effect is to honour `HH_GCP_ENDPOINT`), and a fake `ssh` that prints a banner. To add a demo, drop a `NAME.tape` next to the others that starts like `teaser.tape` (`Output`, then `Source scripts/demo/settings.tape` and `Source scripts/demo/prelude.tape`); no script or Makefile edit is needed. Shared look (theme, font, frame rate, size) lives in `scripts/demo/settings.tape`; more hosts go in `fleet.tsv`. Each GIF must stay under about 1.5 MB (`DEMO_MAX_BYTES`).

`make demos` also renders the [Highlight style gallery](docs/highlight-gallery.md) from the one template `scripts/demo/highlight.tape.tmpl`, once per `picker_highlight` style into `docs/assets/demos/highlight/` (a PNG still for a static style, a GIF for an animated one, each under about 150 KB, `DEMO_STYLE_MAX_BYTES`). The style list and the animated/static split come from the hidden `hh __highlights` command, so a new style needs no script edit; a test fails until its demo exists, and `docs/highlight-gallery.md` needs a section for it. `scripts/demo/run.sh highlights` renders only the gallery, and `DEMO_STYLES="pill shimmer"` limits it to some styles. Tapes and gallery styles share one queue, longest first, and `DEMO_JOBS` of them record at once (default half the cores, at most 6, which timed a full forced run at 236 s against 350 s with 4 on a 12-core Mac; `DEMO_JOBS=1` is serial). The gallery animations run at real speed, so more jobs than the machine can keep up with drop frames: lower it if an image looks off on a busy machine. Each job has its own copy of the Cache and State dirs, so `sync_progress` and `exclude_hosts` cannot disturb the others. A job's report prints when it finishes; after a failure no new job starts, the running ones finish, and the run fails. A recording whose inputs did not change is skipped, so `make demos` after a small edit redoes only what it touched: each image has a stamp in `.cache/demos/` (untracked, `DEMO_STAMP_DIR`) hashing its tape (or the gallery template and style), `scripts/demo/settings.tape`, `prelude.tape`, `env.sh`, the fleet and fakes, the size caps, the output dir and the built `hh`, so any change to the Go code records everything. A missing image is recorded again, and a failed job leaves no stamp. `make demos-all` (or `DEMO_FORCE=1`) ignores the stamps. `DEMO_OUT_DIR` moves every image (default `docs/assets/demos`, the gallery in its `highlight/` subdir); the tests use it so they never touch the repo's images. Run it with your own `DEMO_DIR` if another render may be running: the default scratch dir is shared.

Design decisions are recorded in [docs/adr/](docs/adr/).
