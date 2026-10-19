#!/usr/bin/env bash
# Opt-in smoke test against real GCP, Chef and inventory sources.
# Run by hand: SSHF_LIVE=1 scripts/smoke-live.sh [path/to/sshf]
# Uses your real credentials and a scratch cache; never run in CI.
set -euo pipefail

if [[ "${SSHF_LIVE:-}" != "1" ]]; then
  echo "SSHF_LIVE=1 is not set; refusing to touch real Sources." >&2
  exit 2
fi

SSHF="${1:-sshf}"
export SSHF_CONFIG="${SSHF_CONFIG:-$HOME/.config/sshf/config.toml}"
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
export XDG_CACHE_HOME="$scratch/cache" XDG_STATE_HOME="$scratch/state"

step() { printf '\n== %s\n' "$*"; }

step "version"
"$SSHF" --version

step "sync (exit 0 or 5 accepted)"
rc=0
"$SSHF" sync || rc=$?
if [[ $rc -ne 0 && $rc -ne 5 ]]; then
  echo "sync exited $rc" >&2
  exit 1
fi

step "sources"
"$SSHF" sources

step "search (JSON)"
"$SSHF" search --json '' | head -c 2000
echo

# TODO: extend with checks for the unverified facts listed in spec #13
# (Chef knife JSON shape and pagination, GCP 403 bodies, quota project behavior).
step "done"
