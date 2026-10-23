# picker_layout "side-by-side": the Host detail in a pane to the right of the
# Host list. One of three per-value demos (stacked, side-by-side, auto) that
# docs/ui.md shows side by side. Regenerate with `make demos`.
Output docs/assets/demos/picker_layout_side-by-side.gif
Source scripts/demo/settings.tape

# Same terminal as the other two layout demos; Sets come before the prelude.
Set Width 1300
Set Height 560
Source scripts/demo/prelude.tape

Type "hh --picker-layout side-by-side web prod"
Sleep 1100ms
Enter
Sleep 6750ms
Escape
Sleep 1100ms
