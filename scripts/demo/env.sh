#!/usr/bin/env bash
# Builds the offline demo environment and prints `export` lines for it.
# usage: eval "$(scripts/demo/env.sh DIR HH)"
#   DIR  throwaway directory (created; reused if it exists)
#   HH   the hh binary to demo (copied to DIR/lib/hh)
# Everything lives under DIR: home, config, cache, fake ssh, the generated
# fleet and the demo Chef server. No outside network, no credentials, nothing
# under the real home.
# GCP is not faked: the shipped binary has no endpoint override, so the demo
# fleet comes from a Chef Source and inventory files. The Chef Source reaches
# the demo Chef server (scripts/demo/chef, built on internal/chef/fakechef) on
# a loopback port through the real chef_server_url and ssl_ca_file keys. The
# server runs in the background and stops by itself when DIR/chef is removed,
# which is what the next env.sh run and the runner's cleanup do.
# DEMO_CHEF_BIN names a prebuilt server binary (default: built with `go build`).
# DIR/bin/hh is a thin wrapper that hands DEMO_CHEF_DELAY (seconds, default 0)
# to the server before running hh, so a Sync has time to show its progress bar.
set -euo pipefail

dir="${1:?usage: env.sh DIR HH}"
hh="${2:?usage: env.sh DIR HH}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
# Removing DIR/chef stops a server a previous run left behind.
rm -rf "${dir:?}/fleet" "${dir:?}/home" "${dir:?}/xdg-cache" "${dir:?}/xdg-state" "${dir:?}/bin" "${dir:?}/lib" "${dir:?}/chef"
mkdir -p "$dir/bin" "$dir/lib" "$dir/chef" "$dir/home/.config/hh" "$dir/xdg-cache" "$dir/xdg-state"

cp "$hh" "$dir/lib/hh"
cp "$here/bin/ssh" "$dir/bin/"
cat >"$dir/bin/hh" <<'EOF'
#!/bin/sh
# Demo hh: tells the demo Chef server how long to take, then runs hh.
printf '%s' "${DEMO_CHEF_DELAY:-0}" >"$DEMO_CHEF_DIR/delay" 2>/dev/null || true
exec "$DEMO_REAL_HH" "$@"
EOF
chmod +x "$dir/bin/hh"
"$here/fleet.sh" "$here/fleet.tsv" "$dir/fleet"

chef_bin="${DEMO_CHEF_BIN:-}"
if [[ -z "$chef_bin" ]]; then
  chef_bin="$dir/lib/demochef"
  (cd "$here/../.." && go build -o "$chef_bin" ./scripts/demo/chef)
fi
# Detached from this script's output, or the caller's $(...) would wait for it.
"$chef_bin" -dir "$dir/chef" -nodes "$dir/fleet/chef-nodes.json" >"$dir/chef/log" 2>&1 </dev/null &
chef_pid=$!
disown "$chef_pid"
for _ in $(seq 100); do
  [[ -s "$dir/chef/url" ]] && break
  kill -0 "$chef_pid" 2>/dev/null || { echo "demo Chef server died:" >&2; cat "$dir/chef/log" >&2; exit 1; }
  sleep 0.1
done
[[ -s "$dir/chef/url" ]] || { echo "demo Chef server did not start:" >&2; cat "$dir/chef/log" >&2; exit 1; }

cat >"$dir/home/.config/hh/config.toml" <<EOF
[[source]]
name = "chef"
type = "chef"
client_name = "demo-client"
client_key = "$dir/chef/client.pem"
chef_server_url = "$(cat "$dir/chef/url")"
ssl_ca_file = "$dir/chef/ca.pem"

[[source]]
name = "ansible"
type = "inventory"
paths = ["$dir/fleet/inventory/*.ini"]
EOF

export HOME="$dir/home" XDG_CACHE_HOME="$dir/xdg-cache" XDG_STATE_HOME="$dir/xdg-state"
export HH_CONFIG="$dir/home/.config/hh/config.toml" DEMO_FLEET="$dir/fleet"
export DEMO_CHEF_DIR="$dir/chef" DEMO_CHEF_PID="$chef_pid" DEMO_REAL_HH="$dir/lib/hh"
export PATH="$dir/bin:$PATH"
if ! sync_out="$("$dir/bin/hh" sync 2>&1)"; then
  echo "demo sync failed:" >&2
  echo "$sync_out" >&2
  exit 1
fi

for v in HOME XDG_CACHE_HOME XDG_STATE_HOME HH_CONFIG DEMO_FLEET DEMO_CHEF_DIR DEMO_CHEF_PID DEMO_REAL_HH PATH; do
  printf "export %s='%s'\n" "$v" "${!v}"
done
