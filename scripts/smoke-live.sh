#!/usr/bin/env bash
# Opt-in smoke test against real GCP, Chef and inventory sources.
# Run by hand: HH_LIVE=1 scripts/smoke-live.sh [path/to/hh]
# Uses your real credentials and a scratch cache. CI runs it only against fakes
# (e2e/smoke_live_test.go: fake knife, gcloud and a curl shim on PATH).
set -euo pipefail

if [[ "${HH_LIVE:-}" != "1" ]]; then
  echo "HH_LIVE=1 is not set; refusing to touch real Sources." >&2
  exit 2
fi

HH="${1:-hh}"
export HH_CONFIG="${HH_CONFIG:-$HOME/.config/hh/config.toml}"
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
export XDG_CACHE_HOME="$scratch/cache" XDG_STATE_HOME="$scratch/state"

step() { printf '\n== %s\n' "$*"; }

# preview N: print the first N bytes of stdin. Unlike `head -c`, it reads all
# input first so the upstream command never dies of SIGPIPE.
preview() {
  local f
  f="$(mktemp "$scratch/preview.XXXXXX")"
  cat >"$f"
  head -c "$1" "$f"
  printf '\n[%s bytes total, first %s shown]\n' "$(wc -c <"$f" | tr -d ' ')" "$1"
}

step "version"
"$HH" --version

step "sync (exit 0 or 5 accepted)"
rc=0
"$HH" sync || rc=$?
if [[ $rc -ne 0 && $rc -ne 5 ]]; then
  echo "sync exited $rc" >&2
  exit 1
fi

step "sources"
"$HH" sources

step "search (JSON)"
"$HH" search --json '' | preview 2000
echo

# --- GCP (ticket #19) -------------------------------------------------------
# Answers the open GCP questions in spec #13. Set HH_LIVE_GCP_PROJECT to a
# project you can list and optionally HH_LIVE_GCP_DISABLED_PROJECT (compute
# API disabled), HH_LIVE_GCP_FOLDER (folder ID), HH_LIVE_GCP_QUOTA_PROJECT.
# Record what you observe in a comment on #13.
if [[ -n "${HH_LIVE_GCP_PROJECT:-}" ]]; then
  gcp_token="$(gcloud auth application-default print-access-token)"
  gcp_curl() { curl -sS -H "Authorization: Bearer $gcp_token" "$@"; }
  gcp_project="$HH_LIVE_GCP_PROJECT"

  step "gcp: ADC token via gcloud (hh uses the same command)"
  [[ -n "$gcp_token" ]] && echo "token ok (${#gcp_token} chars)"

  step "gcp: aggregatedList shape (RUNNING, returnPartialSuccess, maxResults=500)"
  gcp_curl -G "https://compute.googleapis.com/compute/v1/projects/$gcp_project/aggregated/instances" \
    --data-urlencode 'filter=status="RUNNING"' --data-urlencode maxResults=500 \
    --data-urlencode returnPartialSuccess=true \
    | tee "$scratch/aggregated.json" | preview 1500
  echo
  echo "-- OPEN Q: exact format of 'unreachables' entries (zone URL vs projects/p/zones/z):"
  grep -A3 '"unreachables"' "$scratch/aggregated.json" || echo "(none returned this time)"

  step "gcp: roles/compute.viewer includes compute.instances.list?"
  echo "(HTTP 200 above with your viewer-only identity answers it; a 403 'forbidden' names the missing permission)"

  if [[ -n "${HH_LIVE_GCP_DISABLED_PROJECT:-}" ]]; then
    step "gcp: disabled-API 403 body (expect reason accessNotConfigured / SERVICE_DISABLED)"
    gcp_curl "https://compute.googleapis.com/compute/v1/projects/$HH_LIVE_GCP_DISABLED_PROJECT/aggregated/instances"
    echo
  fi

  step "gcp: quota project with user ADC (with and without X-Goog-User-Project)"
  gcp_curl -o /dev/null -w 'no quota project: HTTP %{http_code}\n' \
    "https://compute.googleapis.com/compute/v1/projects/$gcp_project/aggregated/instances?maxResults=1"
  if [[ -n "${HH_LIVE_GCP_QUOTA_PROJECT:-}" ]]; then
    gcp_curl -H "X-Goog-User-Project: $HH_LIVE_GCP_QUOTA_PROJECT" -o /dev/null \
      -w 'with quota project: HTTP %{http_code}\n' \
      "https://compute.googleapis.com/compute/v1/projects/$gcp_project/aggregated/instances?maxResults=1"
  fi

  if [[ -n "${HH_LIVE_GCP_FOLDER:-}" ]]; then
    step "gcp: Resource Manager v3 projects.list / folders.list under a folder"
    gcp_curl -G "https://cloudresourcemanager.googleapis.com/v3/projects" \
      --data-urlencode "parent=folders/$HH_LIVE_GCP_FOLDER" --data-urlencode pageSize=5 | preview 800
    echo
    gcp_curl -G "https://cloudresourcemanager.googleapis.com/v3/folders" \
      --data-urlencode "parent=folders/$HH_LIVE_GCP_FOLDER" --data-urlencode pageSize=5 | preview 800
    echo
  fi

  step "gcp: hh sync against a scratch config with one gcp Source"
  gcp_cfg="$scratch/gcp.toml"
  {
    printf '[[source]]\nname = "gcp-live"\ntype = "gcp"\nprojects = ["%s"]\n' "$gcp_project"
    [[ -n "${HH_LIVE_GCP_QUOTA_PROJECT:-}" ]] && printf 'quota_project = "%s"\n' "$HH_LIVE_GCP_QUOTA_PROJECT"
  } >"$gcp_cfg"
  rc=0
  "$HH" --config "$gcp_cfg" sync gcp-live || rc=$?
  [[ $rc -eq 0 || $rc -eq 5 ]] || { echo "gcp sync exited $rc" >&2; exit 1; }
  "$HH" --config "$gcp_cfg" search --json '' | preview 1500
  echo
else
  step "gcp: skipped (set HH_LIVE_GCP_PROJECT to enable)"
fi


# Chef (open questions in spec #13). Needs a working knife config; set
# HH_LIVE_KNIFE_ARGS to e.g. "--profile prod" to select a server.
if command -v knife >/dev/null 2>&1; then
  step "chef: raw knife partial-search JSON shape (first 1500 bytes)"
  # shellcheck disable=SC2086
  knife search node '*:*' -F json -f name=name,fqdn=fqdn,ipaddress=ipaddress,chef_environment=chef_environment,run_list=run_list,tags=tags ${HH_LIVE_KNIFE_ARGS:-} \
    | preview 1500
  echo

  step "chef: row count vs reported results (pagination past 1000 rows)"
  # shellcheck disable=SC2086
  knife search node '*:*' -F json -f name=name ${HH_LIVE_KNIFE_ARGS:-} \
    | python3 -c 'import json,sys; d=json.load(sys.stdin); print("results =", d.get("results"), "rows =", len(d.get("rows", [])))'

  step "chef: nodes with unset fqdn/ipaddress (how null/missing looks)"
  # shellcheck disable=SC2086
  knife search node 'NOT fqdn:* OR NOT ipaddress:*' -F json -f name=name,fqdn=fqdn,ipaddress=ipaddress ${HH_LIVE_KNIFE_ARGS:-} \
    | preview 1500
  echo

  step "chef: tags and run_list shapes"
  # shellcheck disable=SC2086
  knife search node 'tags:*' -F json -f name=name,tags=tags,run_list=run_list ${HH_LIVE_KNIFE_ARGS:-} | preview 1500
  echo

  step "chef: raw knife node list JSON shape (first 1500 bytes)"
  # shellcheck disable=SC2086
  knife node list -F json ${HH_LIVE_KNIFE_ARGS:-} | preview 1500
  echo

  step "chef: node list count vs search row count (chef_list and chef_search agree)"
  # shellcheck disable=SC2086
  listed=$(knife node list -F json ${HH_LIVE_KNIFE_ARGS:-} | python3 -c 'import json,sys; print(len(json.load(sys.stdin)))')
  # shellcheck disable=SC2086
  searched=$(knife search node '*:*' -F json -f name=name ${HH_LIVE_KNIFE_ARGS:-} | python3 -c 'import json,sys; print(len(json.load(sys.stdin).get("rows", [])))')
  echo "listed = $listed searched = $searched"

  step "chef: hh view of Chef Hosts"
  "$HH" search --json chef | preview 1500
  echo
else
  echo "knife not installed; skipping Chef smoke checks" >&2
fi

step "done"
