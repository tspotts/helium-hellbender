#!/usr/bin/env bash
# Turns the fleet table into what the fake Sources serve.
# usage: scripts/demo/fleet.sh FLEET.tsv OUTDIR
#   OUTDIR/chef-nodes.json     the node list the demo Chef server serves
#   OUTDIR/inventory/NAME.ini  one Ansible inventory per `inv:NAME` source
#   OUTDIR/gcp-instances.json  {project: [instance...]} for the demo GCP server
#   OUTDIR/gcp-projects.txt    the projects of the gcp rows, one per line
#   OUTDIR/relbase.json        the /mysqld answer of the demo Relbase server
# A `gcp` row is an instance (groups: comma-separated key=value Labels; vars:
# project, zone, machine_type, instance_id); a `relbase` row is a database
# host (groups: the db names, the first of which is the platform; vars: keyrange,
# tablet_type).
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
    rows[++nrows] = sprintf("{\"name\":\"%s\",\"fqdn\":\"%s\",\"ipaddress\":\"%s\"%s}", $2, $2, $3, body)
    next
  }
  $1 == "gcp" {
    split($4, labels, ",")
    lbody = ""
    for (i in labels) {
      if (labels[i] == "") continue
      split(labels[i], p, "=")
      lbody = lbody (lbody == "" ? "" : ",") sprintf("\"%s\":\"%s\"", p[1], p[2])
    }
    delete v
    n = split($5, kv, " ")
    for (i = 1; i <= n; i++) { split(kv[i], p, "="); v[p[1]] = p[2] }
    split($2, nm, ".")
    inst = sprintf("{\"name\":\"%s\",\"id\":\"%s\",\"status\":\"RUNNING\",\"zone\":\"https://x/zones/%s\",\"machineType\":\"https://x/machineTypes/%s\",\"labels\":{%s},\"networkInterfaces\":[{\"networkIP\":\"%s\"}]}", nm[1], v["instance_id"], v["zone"], v["machine_type"], lbody, $3)
    proj = v["project"]
    if (!(proj in gcp)) gcpprojects[++ngcp] = proj
    gcp[proj] = gcp[proj] (gcp[proj] == "" ? "" : ",") inst
    next
  }
  $1 == "relbase" {
    delete v
    n = split($5, kv, " ")
    for (i = 1; i <= n; i++) { split(kv[i], p, "="); v[p[1]] = p[2] }
    nd = split($4, dbs, ",")
    dbbody = ""; vbody = ""
    for (d = 1; d <= nd; d++) {
      dbbody = dbbody (d > 1 ? "," : "") sprintf("\"%s\":\"%s\"", dbs[d], dbs[d])
      vbody = vbody (d > 1 ? "," : "") sprintf("\"%s\":{\"vt_keyrange\":\"%s\",\"platform\":\"%s\",\"tablet_type\":\"%s\"}", dbs[d], v["keyrange"], dbs[1], v["tablet_type"])
    }
    rel[++nrel] = sprintf("{\"host\":\"%s\",\"enabled\":true,\"dbs\":{%s},\"vitess\":{%s}}", $2, dbbody, vbody)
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
    f = out "/chef-nodes.json"
    print "[" > f
    for (i = 1; i <= nrows; i++) printf "%s%s\n", rows[i], (i < nrows ? "," : "") > f
    print "]" > f
    f = out "/gcp-instances.json"
    printf "{" > f
    for (i = 1; i <= ngcp; i++) printf "%s\"%s\":[%s]", (i > 1 ? "," : ""), gcpprojects[i], gcp[gcpprojects[i]] > f
    print "}" > f
    f = out "/gcp-projects.txt"
    printf "" > f
    for (i = 1; i <= ngcp; i++) print gcpprojects[i] > f
    f = out "/relbase.json"
    printf "{\"status\":\"success\",\"data\":[" > f
    for (i = 1; i <= nrel; i++) printf "%s%s", (i > 1 ? "," : ""), rel[i] > f
    print "]}" > f
    for (key in sec) {
      split(key, kp, SUBSEP)
      inv = out "/inventory/" kp[1] ".ini"
      printf "[%s]\n%s\n", kp[2], sec[key] >> inv
    }
  }
' "$tsv"
