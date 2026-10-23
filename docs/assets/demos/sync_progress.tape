# hh sync on a terminal: a line per Scope, a progress bar with a running time,
# a runtime per Source and a total. The fake knife is slowed to 5s so the bar
# has time to move. Regenerate with `make demos`.
Output docs/assets/demos/sync_progress.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

# Hidden: the demo's fake knife waits this long (scripts/demo/bin/knife).
Hide
Type "export DEMO_KNIFE_DELAY=5"
Enter
Type "clear"
Enter
Show

Type "hh sync"
Sleep 1800ms
Enter
Sleep 13500ms
