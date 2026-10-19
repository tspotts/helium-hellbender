.PHONY: build vet test lint check smoke

build:
	CGO_ENABLED=0 go build -o sshf ./cmd/sshf

vet:
	go vet ./...

# -count=1: the e2e tests build the binary, and Go's test cache cannot see
# source changes, so a cached pass can be stale.
test:
	go test -count=1 ./...

lint:
	shellcheck scripts/*.sh

check: vet test lint

# Opt-in, uses real credentials: make smoke SSHF=/path/to/sshf
smoke: build
	SSHF_LIVE=1 scripts/smoke-live.sh $(or $(SSHF),./sshf)
