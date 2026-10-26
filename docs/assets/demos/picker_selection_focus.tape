# picker_selection "focus": the Selection bold with a ❯, every other row faint.
# One of five per-value demos (marker, bar, focus, tint, arrows) that docs/ui.md
# shows side by side. Regenerate with `make demos`.
Output docs/assets/demos/picker_selection_focus.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

Type "hh --picker-selection focus web prod"
Sleep 1100ms
Enter
Sleep 2500ms
Down
Sleep 900ms
Down
Sleep 900ms
Down
Sleep 2200ms
Escape
Sleep 1100ms
