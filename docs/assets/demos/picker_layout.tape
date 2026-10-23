# Picker Layouts: stacked, side-by-side, and auto switching at 100 columns.
# Each run is `hh --picker-layout NAME`, one flag over one unchanged config.
# Regenerate with `make demos`.
Output docs/assets/demos/picker_layout.gif
Source scripts/demo/settings.tape

# auto only switches at 100 columns, so this demo needs a wider terminal. These
# Sets come before the prelude: vhs only reads Set as a setting up to the first
# command that types.
Set Width 1300
Set Height 560
Source scripts/demo/prelude.tape

Type "hh --picker-layout stacked web prod"
Sleep 1100ms
Enter
Sleep 6750ms
Escape
Sleep 1100ms

Ctrl+L
Sleep 700ms
Type "hh --picker-layout side-by-side web prod"
Sleep 1100ms
Enter
Sleep 6750ms
Escape
Sleep 1100ms

Ctrl+L
Sleep 700ms
# Hidden: vhs cannot resize the terminal mid-recording, so for this run hh is
# wrapped to shrink the pty to 80 columns and restore it, which the Picker sees
# as a window resize (SIGWINCH).
Hide
Type `set +m; c=$(stty size | cut -d' ' -f2); hh() { ( sleep 5.6; stty cols 80; sleep 6.75; stty cols $c ) </dev/tty >/dev/null 2>&1 & command hh "$@"; }`
Enter
Sleep 700ms
Show

Type "hh --picker-layout auto web prod"
Sleep 1100ms
Enter
Sleep 19100ms
Escape
Sleep 1100ms
