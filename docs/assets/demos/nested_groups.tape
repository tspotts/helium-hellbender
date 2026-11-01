# The two nested boxes of a Source tile: a GCP tile's Labels group (web-03 is
# also seen by Chef and inventory, so its tiles sit side by side) and a Relbase
# tile's per-database groups, each headed by its key in `dbs`. Regenerate with
# `make demos`.
Output docs/assets/demos/nested_groups.gif
Source scripts/demo/settings.tape
Set Height 860
Source scripts/demo/prelude.tape

Type "hh"
Sleep 1800ms
Enter
Sleep 1800ms
Type "web-03.prod"
Sleep 7900ms
Escape
Sleep 1100ms
Type "clear"
Enter

Type "hh"
Sleep 1800ms
Enter
Sleep 1800ms
Type "mysql-orders-01"
Sleep 7900ms
Escape
Sleep 700ms
