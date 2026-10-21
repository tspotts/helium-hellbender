.PHONY: build vet test lint check smoke

build:
	CGO_ENABLED=0 go build -o hh ./cmd/hh

vet:
	go vet ./...

# -count=1: the e2e tests build the binary, and Go's test cache cannot see
# source changes, so a cached pass can be stale.
test:
	go test -count=1 ./...

lint:
	shellcheck scripts/*.sh
	shellcheck -s bash internal/cli/completion/hh.bash

check: vet test lint

# Opt-in, uses real credentials: make smoke HH=/path/to/hh
smoke: build
	HH_LIVE=1 scripts/smoke-live.sh $(or $(HH),./hh)
