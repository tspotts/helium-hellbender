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

# Chef (open questions in spec #13). Needs a working knife config; set
# SSHF_LIVE_KNIFE_ARGS to e.g. "--profile prod" to select a server.
if command -v knife >/dev/null 2>&1; then
  step "chef: raw knife partial-search JSON shape (first 1500 bytes)"
  # shellcheck disable=SC2086
  knife search node '*:*' -F json -f name,fqdn,ipaddress,platform,chef_environment,run_list,tags ${SSHF_LIVE_KNIFE_ARGS:-} \
    | head -c 1500
  echo

  step "chef: row count vs reported results (pagination past 1000 rows)"
  # shellcheck disable=SC2086
  knife search node '*:*' -F json -f name ${SSHF_LIVE_KNIFE_ARGS:-} \
    | python3 -c 'import json,sys; d=json.load(sys.stdin); print("results =", d.get("results"), "rows =", len(d.get("rows", [])))'

  step "chef: nodes with unset fqdn/ipaddress (how null/missing looks)"
  # shellcheck disable=SC2086
  knife search node 'NOT fqdn:* OR NOT ipaddress:*' -F json -f name,fqdn,ipaddress ${SSHF_LIVE_KNIFE_ARGS:-} \
    | head -c 1500
  echo

  step "chef: tags and run_list shapes"
  # shellcheck disable=SC2086
  knife search node 'tags:*' -F json -f name,tags,run_list ${SSHF_LIVE_KNIFE_ARGS:-} | head -c 1500
  echo

  step "chef: sshf view of Chef Hosts"
  "$SSHF" search --json chef | head -c 1500
  echo
else
  echo "knife not installed; skipping Chef smoke checks" >&2
fi

# TODO: extend with checks for the unverified facts listed in spec #13
# (GCP 403 bodies, quota project behavior).
step "done"
