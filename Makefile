.PHONY: build vet test lint check cross hooks smoke demos demos-all perf perf-update

# Matches the goreleaser build: -trimpath drops local paths, -s -w strip the
# symbol table and DWARF. CGO_ENABLED=0 already makes the binary static, so no
# -extldflags=-static. For dlv or pprof symbols: make build LDFLAGS=
LDFLAGS ?= -s -w

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o hh ./cmd/hh

vet:
	go vet ./...
	go vet -tags hhprofile ./internal/cli
	go vet -tags hhperf ./perf

# -count=1: the e2e tests build the binary, and Go's test cache cannot see
# source changes, so a cached pass can be stale.
test:
	go test -count=1 ./...
	go test -count=1 -tags hhprofile ./internal/cli

lint:
	@command -v golangci-lint >/dev/null || { echo "golangci-lint not found: install v2.15+ built with the Go in go.mod (brew install golangci-lint, or go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest)" >&2; exit 1; }
	@out=$$(gofmt -l cmd internal e2e perf scripts); [ -z "$$out" ] || { echo "gofmt needed:" >&2; echo "$$out" >&2; exit 1; }
	golangci-lint run ./...
	golangci-lint run --build-tags hhtest,hhprofile,hhperf ./...
	shellcheck scripts/*.sh scripts/hooks/* scripts/demo/*.sh scripts/demo/bin/*
	shellcheck -s bash internal/cli/completion/hh.bash

check: vet test lint

# What CI's cross-compile and goreleaser jobs covered. Needs goreleaser.
cross:
	@command -v goreleaser >/dev/null || { echo "goreleaser not found: brew install goreleaser" >&2; exit 1; }
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o /dev/null ./cmd/hh
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/hh
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/hh
	goreleaser check

# Outside check and the pre-push hook: benchmarks are slow and their time is
# noisy. Run before goreleaser release. Holds the Picker frame, Search, merge
# and Cache load to perf/baseline.json, and the loaded Cache's heap.
perf:
	go test -count=1 -tags hhperf ./perf

# Records the Performance Baseline from this machine's run. Commit the diff
# with the change that moved it, and say why in the PR. A change to the perf
# fixture (internal/perfbase) moves the Baseline too, so re-record in the same
# commit.
perf-update:
	go test -count=1 -tags hhperf ./perf -update

# Opt-in: run make check and make cross before every push.
hooks:
	@command -v git-lfs >/dev/null || { echo "git-lfs not found: brew install git-lfs (demo images live in Git LFS)" >&2; exit 1; }
	git lfs install --local --skip-repo
	git config core.hooksPath scripts/hooks

# Opt-in, uses real credentials: make smoke HH=/path/to/hh
smoke: build
	HH_LIVE=1 scripts/smoke-live.sh $(or $(HH),./hh)

# Manual, outside check and cross: re-records every docs/assets/demos/*.tape
# against the offline demo fleet, skipping what no input changed (demos-all
# records everything). make demos ONLY="melt drip" records just those tapes and
# gallery styles. Needs vhs (brew install vhs).
VHS ?= vhs
demos:
	@command -v $(VHS) >/dev/null || { echo "vhs not found: brew install vhs (it needs ffmpeg and ttyd)" >&2; exit 1; }
	HH_DEMOS=1 VHS=$(VHS) DEMO_ONLY="$(ONLY)" scripts/demo/run.sh

demos-all:
	@command -v $(VHS) >/dev/null || { echo "vhs not found: brew install vhs (it needs ffmpeg and ttyd)" >&2; exit 1; }
	HH_DEMOS=1 DEMO_FORCE=1 VHS=$(VHS) scripts/demo/run.sh
