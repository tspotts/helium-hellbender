# Picker Layouts: stacked, side-by-side, and auto switching at 100 columns.
# Each run first shows the config line being set. Regenerate with `make demos`.
Output docs/assets/demos/picker_layout.gif
Source scripts/demo/settings.tape

# auto only switches at 100 columns, so this demo needs a wider terminal. These
# Sets come before the prelude: vhs only reads Set as a setting up to the first
# command that types.
Set Width 1300
Set Height 560
Source scripts/demo/prelude.tape

# Hidden: setcfg puts the line it reads on stdin ahead of the demo Sources.
Hide
Type "cp $HH_CONFIG ~/sources.toml; setcfg() { { echo '[settings]'; cat; cat ~/sources.toml; } > $HH_CONFIG; }"
Enter
Sleep 300ms
Ctrl+L
Sleep 300ms
Show

Type `echo 'picker_layout = "stacked"' | setcfg`
Sleep 500ms
Enter
Type "hh web prod"
Enter
Sleep 3s
Escape
Sleep 500ms

Ctrl+L
Sleep 300ms
Type `echo 'picker_layout = "side-by-side"' | setcfg`
Sleep 500ms
Enter
Type "hh web prod"
Enter
Sleep 3s
Escape
Sleep 500ms

Ctrl+L
Sleep 300ms
# Hidden: vhs cannot resize the terminal mid-recording, so for this run hh is
# wrapped to shrink the pty to 80 columns and restore it, which the Picker sees
# as a window resize (SIGWINCH).
Hide
Type `set +m; c=$(stty size | cut -d' ' -f2); hh() { ( sleep 2.5; stty cols 80; sleep 3; stty cols $c ) </dev/tty >/dev/null 2>&1 & command hh "$@"; }`
Enter
Sleep 300ms
Show

Type `echo 'picker_layout = "auto"' | setcfg`
Sleep 500ms
Enter
Type "hh web prod"
Enter
Sleep 8500ms
Escape
Sleep 500ms
