#!/usr/bin/env bash
# Opt-in smoke test against real GCP, Chef and inventory sources.
# Run by hand: HH_LIVE=1 scripts/smoke-live.sh [path/to/hh]
# (HH_LIVE_INVENTORY=GLOB adds an inventory to the Example config check;
# scripts/smoke-inventory.ini is a small one to use when you have no real one.
# scripts/smoke-acme.sh runs this with Etsy's GCP project and Chef server.)
# Uses your real credentials and a scratch cache. CI runs it only against fakes
# (e2e/smoke_live_test.go: fake Chef server, gcloud and a curl shim on PATH).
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

# example_entry TYPE [KEY TOML_VALUE]...: the Example config's entry for the
# Source type (hh example-config TYPE) with each KEY set to TOML_VALUE, or its
# line dropped when TOML_VALUE is empty (keys before the first table only). The Templates are never copied here.
example_entry() {
  local out k
  out="$("$HH" example-config "$1")"
  shift
  while [[ $# -gt 0 ]]; do
    k="$1"
    out="$(printf '%s\n' "$out" | VAL="$2" awk -v k="$k" \
      '/^\[\[?source\./ { tables = 1 } !tables && index($0, k " =") == 1 { if (ENVIRON["VAL"] != "") print k " = " ENVIRON["VAL"]; next } { print }')"
    shift 2
  done
  printf '%s\n' "$out"
}

# gcp_entry: the Example's gcp entry for HH_LIVE_GCP_PROJECT, without the keys
# that widen it to folders or organizations, and without the Software inventory.
gcp_entry() {
  local quota=""
  [[ -n "${HH_LIVE_GCP_QUOTA_PROJECT:-}" ]] && quota="\"$HH_LIVE_GCP_QUOTA_PROJECT\""
  example_entry gcp folders '' organizations '' include '' exclude '' workers '' inventory_packages '' \
    projects "[\"$HH_LIVE_GCP_PROJECT\"]" quota_project "$quota"
}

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

  step "gcp: ADC token via gcloud (for the curl probes below; hh itself never runs gcloud)"
  [[ -n "$gcp_token" ]] && echo "token ok (${#gcp_token} chars)"

  # Records what hh's own token exchange sees (ADR 0003): the real response to
  # an authorized_user refresh, and to a refresh token Google has never issued
  # (the invalid_grant case). Paste both over the UNVERIFIED fixtures in
  # e2e/gcp_test.go and e2e/gcp_credentials_test.go. Secrets are read from the
  # credentials file and sent on stdin, never printed or put in argv.
  step "gcp: token endpoint responses (what hh's exchange sees)"
  adc="${GOOGLE_APPLICATION_CREDENTIALS:-${CLOUDSDK_CONFIG:-$HOME/.config/gcloud}/application_default_credentials.json}"
  if ! command -v jq >/dev/null; then
    echo "skipped (needs jq)"
  elif [[ "$(jq -r .type "$adc" 2>/dev/null)" != "authorized_user" ]]; then
    echo "skipped ($adc is not an authorized_user credentials file)"
  else
    token_url="https://oauth2.googleapis.com/token"
    token_post() { # POST the form on stdin; print the status, leave the body in token.json
      rm -f "$scratch/token.json"
      curl -sS --max-time 30 -o "$scratch/token.json" -w 'HTTP %{http_code}\n' -X POST \
        -H 'Content-Type: application/x-www-form-urlencoded' --data-binary @- "$token_url"
    }
    # A failed probe is reported, not fatal: the steps after it still run.
    echo "-- refresh with the real refresh token (secrets removed):"
    if jq -j '"grant_type=refresh_token&client_id=\(.client_id|@uri)&client_secret=\(.client_secret|@uri)&refresh_token=\(.refresh_token|@uri)"' "$adc" | token_post; then
      jq 'del(.access_token, .id_token, .refresh_token) + {access_token_present: has("access_token"), id_token_present: has("id_token")}' "$scratch/token.json"
    else
      echo "token request failed (curl exit $?)"
    fi
    echo "-- refresh with a refresh token Google never issued (expect HTTP 400, error invalid_grant):"
    if jq -j '"grant_type=refresh_token&client_id=\(.client_id|@uri)&client_secret=\(.client_secret|@uri)&refresh_token=never-issued"' "$adc" | token_post; then
      cat "$scratch/token.json"
      echo
    else
      echo "token request failed (curl exit $?)"
    fi
  fi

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
  gcp_entry >"$gcp_cfg"
  rc=0
  "$HH" --config "$gcp_cfg" sync gcp || rc=$?
  [[ $rc -eq 0 || $rc -eq 5 ]] || { echo "gcp sync exited $rc" >&2; exit 1; }
  "$HH" --config "$gcp_cfg" search --json '' | preview 1500
  echo
else
  step "gcp: skipped (set HH_LIVE_GCP_PROJECT to enable)"
fi


# Chef (spec #212). Opt-in on credentials: set CHEFRECORD_CLIENT_NAME,
# CHEFRECORD_CLIENT_KEY and CHEFRECORD_SERVER_URL (https, with
# /organizations/<org>), and CHEFRECORD_SSL_CA_FILE if the server's CA is not a
# system root. The probes are scripts/chefrecord, which signs with the same code
# as hh; the last step runs hh itself, which needs a chef Source in HH_CONFIG
# that reaches the same server. Never prints headers or key material.
if [[ -n "${CHEFRECORD_CLIENT_NAME:-}" && -n "${CHEFRECORD_CLIENT_KEY:-}" && -n "${CHEFRECORD_SERVER_URL:-}" ]]; then
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  chefrecord() { (cd "$root" && go run ./scripts/chefrecord "$@"); }

  step "chef: raw partial-search first page (first 1500 bytes)"
  chefrecord -probe first-page | preview 1500
  echo

  step "chef: total reported vs rows fetched (paging past 1000 rows)"
  chefrecord -count

  step "chef: nodes with unset fqdn/ipaddress (how null/missing looks)"
  chefrecord -query 'NOT fqdn:* OR NOT ipaddress:*' | preview 1500
  echo

  step "chef: nodes with tags or roles (how a list looks; the tag and role fixtures stay UNVERIFIED until this is recorded)"
  chefrecord -query 'tags:* OR roles:*' | preview 1500
  echo

  step "chef: malformed query (expect HTTP 400 and its message)"
  chefrecord -probe bad-query | preview 1500
  echo

  step "chef: hh sync and search of Chef Hosts"
  rc=0
  "$HH" sync || rc=$?
  [[ $rc -eq 0 || $rc -eq 5 ]] || { echo "sync exited $rc" >&2; exit 1; }
  "$HH" search --json chef | preview 1500
  echo
else
  echo "chef: skipped (set CHEFRECORD_CLIENT_NAME, CHEFRECORD_CLIENT_KEY and CHEFRECORD_SERVER_URL to enable)"
fi

# The Example config on real data: sample each live Source, then check the
# Example's Templates against the Samples. Any problem fails the script.
# Sources: HH_LIVE_INVENTORY (an inventory path glob), HH_LIVE_GCP_PROJECT and
# the CHEFRECORD_* variables.
example_cfg="$scratch/example.toml"
example_names=()
: >"$example_cfg"
if [[ -n "${HH_LIVE_INVENTORY:-}" ]]; then
  example_entry inventory paths "[\"$HH_LIVE_INVENTORY\"]" stale_after '' exclude_hosts '' >>"$example_cfg"
  example_names+=(static)
fi
if [[ -n "${HH_LIVE_GCP_PROJECT:-}" ]]; then
  gcp_entry >>"$example_cfg"
  example_names+=(gcp)
fi
if [[ -n "${CHEFRECORD_CLIENT_NAME:-}" && -n "${CHEFRECORD_CLIENT_KEY:-}" && -n "${CHEFRECORD_SERVER_URL:-}" ]]; then
  ca=""
  [[ -n "${CHEFRECORD_SSL_CA_FILE:-}" ]] && ca="\"$CHEFRECORD_SSL_CA_FILE\""
  example_entry chef client_name "\"$CHEFRECORD_CLIENT_NAME\"" client_key "\"$CHEFRECORD_CLIENT_KEY\"" \
    chef_server_url "\"$CHEFRECORD_SERVER_URL\"" ssl_ca_file "$ca" query '' >>"$example_cfg"
  example_names+=(chef)
fi
if [[ ${#example_names[@]} -gt 0 ]]; then
  step "example config: hh sample (${example_names[*]})"
  for name in "${example_names[@]}"; do
    "$HH" --config "$example_cfg" sample "$name" | preview 600
  done
  step "example config: hh config check (zero problems required)"
  "$HH" --config "$example_cfg" config check || { echo "config check found problems in the Example config" >&2; exit 1; }
else
  step "example config: skipped (set HH_LIVE_INVENTORY, HH_LIVE_GCP_PROJECT or the CHEFRECORD_* variables)"
fi

step "done"
