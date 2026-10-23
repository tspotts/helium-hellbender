# picker_layout "auto": side by side at 100 columns or more, stacked when
# narrower, switching as the terminal is resized. One of three per-value demos
# (stacked, side-by-side, auto) that docs/ui.md shows side by side.
# Regenerate with `make demos`.
Output docs/assets/demos/picker_layout_auto.gif
Source scripts/demo/settings.tape

# Same terminal as the other two layout demos; Sets come before the prelude.
Set Width 1300
Set Height 560
Source scripts/demo/prelude.tape

# Hidden: vhs cannot resize the terminal mid-recording, so hh is wrapped to
# shrink the pty to 80 columns and restore it, which the Picker sees as a
# window resize (SIGWINCH).
Hide
Type `set +m; c=$(stty size | cut -d' ' -f2); hh() { ( sleep 5.6; stty cols 80; sleep 6.75; stty cols $c ) </dev/tty >/dev/null 2>&1 & command hh "$@"; }`
Enter
Sleep 700ms
Type "clear"
Enter
Show

Type "hh --picker-layout auto web prod"
Sleep 1100ms
Enter
Sleep 19100ms
Escape
Sleep 1100ms
