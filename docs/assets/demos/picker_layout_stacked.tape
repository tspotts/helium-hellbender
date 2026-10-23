# picker_layout "stacked": the Host detail below the Host list. One of three
# per-value demos (stacked, side-by-side, auto) that docs/ui.md shows side by
# side. The terminal size is the same in all three. Regenerate with `make demos`.
Output docs/assets/demos/picker_layout_stacked.gif
Source scripts/demo/settings.tape

# auto only switches at 100 columns, so these demos need a wider terminal. These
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
