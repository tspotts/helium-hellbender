#!/usr/bin/env bash
# Turns the fleet table into what the fake Sources serve.
# usage: scripts/demo/fleet.sh FLEET.tsv OUTDIR
#   OUTDIR/knife.json          what the fake knife prints (chef rows)
#   OUTDIR/inventory/NAME.ini  one Ansible inventory per `inv:NAME` source
# The table format is described at the top of fleet.tsv. To add hosts, add
# rows there; nothing in this script names a host.
set -euo pipefail

tsv="${1:?usage: fleet.sh FLEET.tsv OUTDIR}"
out="${2:?usage: fleet.sh FLEET.tsv OUTDIR}"
mkdir -p "$out/inventory"

awk -F'\t' -v out="$out" '
  /^#/ || NF == 0 { next }
  $1 == "chef" {
    split($5, kv, " ")
    body = ""
    for (i in kv) {
      split(kv[i], p, "=")
      body = body sprintf(",\"%s\":\"%s\"", p[1], p[2])
    }
    rows[++nrows] = sprintf("{\"\": {\"name\":\"%s\",\"fqdn\":\"%s\",\"ipaddress\":\"%s\"%s}}", $2, $2, $3, body)
    next
  }
  $1 ~ /^inv:/ {
    file = substr($1, 5)
    files[file] = 1
    n = split($4, groups, ",")
    for (g = 1; g <= n; g++) {
      key = file SUBSEP groups[g]
      line = $2 " ansible_host=" $3
      if (g == 1) line = line " " $5
      sec[key] = sec[key] line "\n"
    }
    next
  }
  { print "fleet.sh: unknown source " $1 > "/dev/stderr"; bad = 1 }
  END {
    if (bad) exit 1
    f = out "/knife.json"
    printf "{\"results\": %d, \"rows\": [\n", nrows > f
    for (i = 1; i <= nrows; i++) printf "%s%s\n", rows[i], (i < nrows ? "," : "") > f
    print "]}" > f
    for (key in sec) {
      split(key, kp, SUBSEP)
      inv = out "/inventory/" kp[1] ".ini"
      printf "[%s]\n%s\n", kp[2], sec[key] >> inv
    }
  }
' "$tsv"
