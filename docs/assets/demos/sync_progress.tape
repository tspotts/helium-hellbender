# hh sync on a terminal: a line per Scope, a progress bar with a running time,
# a runtime per Source and a total. The demo Chef server is slowed to 5s so the bar
# has time to move. Regenerate with `make demos`.
Output docs/assets/demos/sync_progress.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

# Hidden: the demo Chef server waits this long (scripts/demo/chef).
Hide
Type "export DEMO_CHEF_DELAY=5"
Enter
Type "clear"
Enter
Show

Type "hh sync"
Sleep 1800ms
Enter
Sleep 13500ms
