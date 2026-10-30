#!/usr/bin/env bash
# make smoke against Etsy's real GCP project, Chef server and a small static
# inventory. Uses your credentials. Any variable set in the environment wins
# over the default here: HH_LIVE_GCP_PROJECT=other HH_LIVE=1 scripts/smoke-etsy.sh
# Refuses to run without HH_LIVE=1 from the caller.
set -euo pipefail

if [[ "${HH_LIVE:-}" != "1" ]]; then
  echo "HH_LIVE=1 is not set; refusing to touch real Sources." >&2
  exit 2
fi

cd "$(dirname "$0")/.."

export HH_CONFIG="${HH_CONFIG:-$HOME/.config/hh/config.toml}"
export HH_LIVE_INVENTORY="${HH_LIVE_INVENTORY:-./scripts/smoke-inventory.ini}"
export HH_LIVE_GCP_PROJECT="${HH_LIVE_GCP_PROJECT:-etsy-mysql-dev}"
export CHEFRECORD_CLIENT_NAME="${CHEFRECORD_CLIENT_NAME:-etsy-devs}"
export CHEFRECORD_CLIENT_KEY="${CHEFRECORD_CLIENT_KEY:-$HOME/.chef/chef-saas.pem}"
export CHEFRECORD_SERVER_URL="${CHEFRECORD_SERVER_URL:-https://etsy-server.saas.chef.io/organizations/etsy-org}"

exec make smoke HH="${HH:-./hh}"
