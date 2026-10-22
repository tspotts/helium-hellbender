#!/usr/bin/env bash
# Builds the offline demo environment and prints `export` lines for it.
# usage: eval "$(scripts/demo/env.sh DIR HH)"
#   DIR  throwaway directory (created; reused if it exists)
#   HH   the hh binary to demo (copied to DIR/bin/hh)
# Everything lives under DIR: home, config, cache, fake knife and ssh, the
# generated fleet. No network, no credentials, nothing under the real home.
# GCP is not faked: the shipped binary has no endpoint override, so the demo
# fleet comes from a Chef Source (fake knife) and inventory files.
set -euo pipefail

dir="${1:?usage: env.sh DIR HH}"
hh="${2:?usage: env.sh DIR HH}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
rm -rf "${dir:?}/fleet" "${dir:?}/home" "${dir:?}/xdg-cache" "${dir:?}/xdg-state" "${dir:?}/bin"
mkdir -p "$dir/bin" "$dir/home/.config/hh" "$dir/xdg-cache" "$dir/xdg-state"

cp "$hh" "$dir/bin/hh"
cp "$here/bin/ssh" "$here/bin/knife" "$dir/bin/"
"$here/fleet.sh" "$here/fleet.tsv" "$dir/fleet"

cat >"$dir/home/.config/hh/config.toml" <<EOF
[[source]]
name = "chef"
type = "chef"

[[source]]
name = "ansible"
type = "inventory"
paths = ["$dir/fleet/inventory/*.ini"]
EOF

export HOME="$dir/home" XDG_CACHE_HOME="$dir/xdg-cache" XDG_STATE_HOME="$dir/xdg-state"
export HH_CONFIG="$dir/home/.config/hh/config.toml" DEMO_FLEET="$dir/fleet"
export PATH="$dir/bin:$PATH"
if ! sync_out="$("$dir/bin/hh" sync 2>&1)"; then
  echo "demo sync failed:" >&2
  echo "$sync_out" >&2
  exit 1
fi

for v in HOME XDG_CACHE_HOME XDG_STATE_HOME HH_CONFIG DEMO_FLEET PATH; do
  printf "export %s='%s'\n" "$v" "${!v}"
done
