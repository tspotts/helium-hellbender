# Make ran recipes with /bin/sh whatever PATH held; keep that.
set shell := ["/bin/sh", "-cu"]

# Matches the goreleaser build: -trimpath drops local paths, -s -w strip the
# symbol table and DWARF. CGO_ENABLED=0 already makes the binary static, so no
# -extldflags=-static. For dlv or pprof symbols: just build ""
[doc("Build ./hh the way goreleaser does")]
build ldflags="-s -w":
    CGO_ENABLED=0 go build -trimpath -ldflags="{{ ldflags }}" -o hh ./cmd/hh

vet:
    go vet ./...
    go vet -tags hhprofile ./internal/cli
    go vet -tags hhperf ./perf

# -count=1: the e2e tests build the binary, and Go's test cache cannot see
# source changes, so a cached pass can be stale.
[doc("Run the tests with -count=1")]
test:
    go test -count=1 ./...
    go test -count=1 -tags hhprofile ./internal/cli

lint:
    @command -v golangci-lint >/dev/null || { echo "golangci-lint not found: install v2.15+ built with the Go in go.mod (brew install golangci-lint, or go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest)" >&2; exit 1; }
    @out=$(gofmt -l cmd internal e2e perf scripts); [ -z "$out" ] || { echo "gofmt needed:" >&2; echo "$out" >&2; exit 1; }
    golangci-lint run ./...
    golangci-lint run --build-tags hhtest,hhprofile,hhperf ./...
    shellcheck scripts/*.sh scripts/hooks/* scripts/demo/*.sh scripts/demo/bin/*
    shellcheck -s bash internal/cli/completion/hh.bash
    shellcheck -s bash internal/cli/shellinit/hh.bash

check: vet test lint names

# Fixtures and docs use fake names only: the repository is public (ADR 0017).
[doc("Fail if a tracked file names a real internal system")]
names:
    scripts/check-no-internal-names.sh

# What CI's cross-compile and goreleaser jobs covered. Needs goreleaser.
[doc("Cross-compile the release targets and check goreleaser")]
cross:
    @command -v goreleaser >/dev/null || { echo "goreleaser not found: brew install goreleaser" >&2; exit 1; }
    CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o /dev/null ./cmd/hh
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/hh
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/hh
    goreleaser check

# Outside check and the pre-push hook: benchmarks are slow and their time is
# noisy. Run before goreleaser release. Holds the Picker frame, Search, merge
# and Cache load to perf/baseline.json, and the loaded Cache's heap.
[doc("Hold the Performance Baseline (slow; not in check)")]
perf:
    go test -count=1 -tags hhperf ./perf

# Records the Performance Baseline from this machine's run. Commit the diff
# with the change that moved it, and say why in the PR. A change to the perf
# fixture (internal/perfbase) moves the Baseline too, so re-record in the same
# commit.
[doc("Re-record the Performance Baseline")]
perf-update:
    go test -count=1 -tags hhperf ./perf -update

# Opt-in: run just check and just cross before every push.
hooks:
    @command -v git-lfs >/dev/null || { echo "git-lfs not found: brew install git-lfs (demo images live in Git LFS)" >&2; exit 1; }
    git lfs install --local --skip-repo
    git config core.hooksPath scripts/hooks

# Opt-in, uses real credentials: just smoke /path/to/hh
smoke hh="./hh": build
    HH_LIVE=1 scripts/smoke-live.sh {{ hh }}

vhs := env("VHS", "vhs")

# Manual, outside check and cross: re-records every docs/assets/demos/*.tape
# against the offline demo fleet, skipping what no input changed (demos-all
# records everything). just demos "melt drip" records just those tapes and
# gallery styles. Needs vhs (brew install vhs).
[doc("Re-record stale demos, or just the named ones")]
demos only="":
    @command -v {{ vhs }} >/dev/null || { echo "vhs not found: brew install vhs (it needs ffmpeg and ttyd)" >&2; exit 1; }
    HH_DEMOS=1 VHS={{ vhs }} DEMO_ONLY="{{ only }}" scripts/demo/run.sh

[doc("Re-record every demo")]
demos-all:
    @command -v {{ vhs }} >/dev/null || { echo "vhs not found: brew install vhs (it needs ffmpeg and ttyd)" >&2; exit 1; }
    HH_DEMOS=1 DEMO_FORCE=1 VHS={{ vhs }} scripts/demo/run.sh
