#!/usr/bin/env bash
# Builds the offline demo environment and prints `export` lines for it.
# usage: eval "$(scripts/demo/env.sh DIR HH)"
#   DIR  throwaway directory (created; reused if it exists)
#   HH   the hh binary to demo (copied to DIR/lib/hh)
# Everything lives under DIR: home, config, cache, fake ssh, the generated
# fleet and the demo servers. No outside network, no real credentials, nothing
# under the real home.
# The demo binary is built with -tags hhtest (scripts/demo/run.sh), which is
# the one way it differs from the shipped one: that tag honours
# HH_GCP_ENDPOINT, how the GCP Source reaches the demo GCP server
# (scripts/demo/gcp) on a loopback port. GOOGLE_APPLICATION_CREDENTIALS names a
# throwaway authorized_user file, and the demo server's /token answers it. The
# Relbase Source reaches the demo Relbase (scripts/demo/relbase) through its
# url key. The Chef Source reaches the demo Chef server (scripts/demo/chef,
# built on internal/chef/fakechef) on a loopback port through the real
# chef_server_url and ssl_ca_file keys. Each server runs in the background and
# stops by itself when its directory (DIR/chef, DIR/gcp, DIR/relbase) is
# removed, which is what the next env.sh run and the runner's cleanup do.
# DEMO_CHEF_BIN, DEMO_GCP_BIN and DEMO_RELBASE_BIN name prebuilt server
# binaries (default: built with `go build`).
# DIR/bin/hh is a thin wrapper that hands DEMO_CHEF_DELAY (seconds, default 0)
# to the server before running hh, so a Sync has time to show its progress bar.
set -euo pipefail

dir="${1:?usage: env.sh DIR HH}"
hh="${2:?usage: env.sh DIR HH}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
# Removing the server directories stops servers a previous run left behind.
rm -rf "${dir:?}/fleet" "${dir:?}/home" "${dir:?}/xdg-cache" "${dir:?}/xdg-state" "${dir:?}/bin" "${dir:?}/lib" "${dir:?}/chef" "${dir:?}/gcp" "${dir:?}/relbase"
mkdir -p "$dir/bin" "$dir/lib" "$dir/chef" "$dir/gcp" "$dir/relbase" "$dir/home/.config/hh" "$dir/xdg-cache" "$dir/xdg-state"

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

# start_fake NAME LABEL BIN ARGS...: runs the demo server BIN (built from
# scripts/demo/NAME when BIN is empty) in the background, and waits for it to
# write DIR/NAME/url. Sets fake_pid.
start_fake() {
  local name="$1" label="$2" bin="$3"
  shift 3
  if [[ -z "$bin" ]]; then
    bin="$dir/lib/demo$name"
    (cd "$here/../.." && go build -o "$bin" "./scripts/demo/$name")
  fi
  # Detached from this script's output, or the caller's $(...) would wait for it.
  "$bin" -dir "$dir/$name" "$@" >"$dir/$name/log" 2>&1 </dev/null &
  fake_pid=$!
  disown "$fake_pid"
  for _ in $(seq 100); do
    [[ -s "$dir/$name/url" ]] && break
    kill -0 "$fake_pid" 2>/dev/null || { echo "demo $label server died:" >&2; cat "$dir/$name/log" >&2; exit 1; }
    sleep 0.1
  done
  [[ -s "$dir/$name/url" ]] || { echo "demo $label server did not start:" >&2; cat "$dir/$name/log" >&2; exit 1; }
}

start_fake chef Chef "${DEMO_CHEF_BIN:-}" -nodes "$dir/fleet/chef-nodes.json"
chef_pid=$fake_pid
start_fake gcp GCP "${DEMO_GCP_BIN:-}" -instances "$dir/fleet/gcp-instances.json"
start_fake relbase Relbase "${DEMO_RELBASE_BIN:-}" -data "$dir/fleet/relbase.json"

# A throwaway authorized_user file: the demo GCP server's /token answers any
# refresh, so nothing here is a credential.
cat >"$dir/gcp/adc.json" <<'ADC'
{"type":"authorized_user","client_id":"demo-client-id","client_secret":"demo-client-secret","refresh_token":"demo-refresh-token"}
ADC
gcp_projects="$(awk 'BEGIN { printf "[" } { printf "%s\"%s\"", (NR > 1 ? ", " : ""), $0 } END { printf "]" }' "$dir/fleet/gcp-projects.txt")"

cat >"$dir/home/.config/hh/config.toml" <<EOF
[[source]]
name = "chef"
type = "chef"
client_name = "demo-client"
client_key = "$dir/chef/client.pem"
chef_server_url = "$(cat "$dir/chef/url")"
ssl_ca_file = "$dir/chef/ca.pem"
# The Templates of the Example config's chef entry (hh example-config).
host_name = '{{ if .fqdn }}{{ .fqdn }}{{ else }}{{ .name }}{{ end }}'
keys = [
  '{{ qualified .ipaddress }}',
  '{{ qualified host_name }}',
  '{{ qualified .name }}',
]
[source.fields]
name = "name"
fqdn = "fqdn"
ipaddress = "ipaddress"
platform_version = "platform_version"
policy_group = "policy_group"
policy_name = "policy_name"
roles = "roles"
tags = "tags"
[[source.row]]
label = "platform_version"
value = '{{ .platform_version }}'
[[source.row]]
label = "policy_group"
value = '{{ .policy_group }}'
optional = true
[[source.row]]
label = "policy_name"
value = '{{ .policy_name }}'
optional = true
[[source.row]]
label = "role"
value = '{{ .roles }}'
optional = true
[[source.row]]
label = "tag"
value = '{{ .tags }}'
optional = true

[[source]]
name = "ansible"
type = "inventory"
paths = ["$dir/fleet/inventory/*.ini"]
# The Templates of the Example config's inventory entry (hh example-config).
host_name = '{{ .name }}'
keys = [
  '{{ qualified .vars.ansible_host }}',
  '{{ qualified host_name }}',
]
[[source.row]]
label = "group"
value = '{{ .groups | sort }}'
[[source.row]]
value = '''{{ range sort (keys .vars) }}{{ . }}={{ index \$.vars . }}
{{ end }}'''

[[source]]
name = "gcp"
type = "gcp"
projects = $gcp_projects
fields = ["id", "name", "zone", "machineType", "labels", "networkInterfaces(networkIP,accessConfigs/natIP)"]
host_name = '{{ .name }}.{{ .zone | basename }}.c.{{ .zone | project_of }}.internal'
keys = [
'''{{ range .networkInterfaces }}{{ .networkIP }}
{{ range .accessConfigs }}{{ .natIP }}
{{ end }}{{ end }}''',
'{{ qualified host_name }}',
]
[[source.row]]
label = "instance_id"
value = '{{ .id }}'
[[source.row]]
label = "machine_type"
value = '{{ .machineType | basename }}'
[[source.row]]
label = "project"
value = '{{ .zone | project_of }}'
[[source.row]]
label = "zone"
value = '{{ .zone | basename }}'
[[source.row]]
group = "labels"
value = '''{{ range \$k, \$v := .labels }}{{ \$k }}={{ \$v }}
{{ end }}'''

[[source]]
name = "relbase"
type = "relbase"
url = "$(cat "$dir/relbase/url")"
# The Templates of the Example config's relbase entry (hh example-config).
host_name = '{{ .host }}'
keys = ['{{ qualified .host }}']
[[source.row]]
label = "dataset"
value = '{{ .dataset }}'
[[source.row]]
label = "db_class"
value = '{{ .db_class }}'
[[source.row]]
label = "enabled"
value = '{{ .enabled }}'
[[source.row]]
label = "is_vitess_native"
value = '{{ .is_vitess_native }}'
[[source.row]]
label = "side"
value = '{{ .side }}'
[[source.row]]
label = "zone"
value = '{{ .zone }}'
[[source.row]]
label = "db"
value = '{{ keys .dbs }}'
group = "database"
optional = true
[[source.row]]
label = "keyrange"
value = '{{ pluck "vt_keyrange" .vitess | uniq | sort }}'
group = "database"
optional = true
[[source.row]]
label = "tablet_type"
value = '{{ pluck "tablet_type" .vitess | uniq | sort }}'
group = "database"
optional = true
EOF

export HOME="$dir/home" XDG_CACHE_HOME="$dir/xdg-cache" XDG_STATE_HOME="$dir/xdg-state"
export HH_CONFIG="$dir/home/.config/hh/config.toml" DEMO_FLEET="$dir/fleet"
gcp_url="$(cat "$dir/gcp/url")"
export GOOGLE_APPLICATION_CREDENTIALS="$dir/gcp/adc.json" HH_GCP_ENDPOINT="$gcp_url"
export DEMO_CHEF_DIR="$dir/chef" DEMO_CHEF_PID="$chef_pid" DEMO_REAL_HH="$dir/lib/hh"
export PATH="$dir/bin:$PATH"
if ! sync_out="$("$dir/bin/hh" sync 2>&1)"; then
  echo "demo sync failed:" >&2
  echo "$sync_out" >&2
  exit 1
fi

for v in HOME XDG_CACHE_HOME XDG_STATE_HOME HH_CONFIG GOOGLE_APPLICATION_CREDENTIALS HH_GCP_ENDPOINT DEMO_FLEET DEMO_CHEF_DIR DEMO_CHEF_PID DEMO_REAL_HH PATH; do
  printf "export %s='%s'\n" "$v" "${!v}"
done
