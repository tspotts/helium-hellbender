# picker_empty_choices "keep": the Empty Choice 18.04 of
# `prod platform_version:` is shown like any other choice. One of three
# per-value demos (dim, hide, keep) that docs/ui.md shows side by side.
# Regenerate with `make demos`.
Output docs/assets/demos/picker_empty_choices_keep.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

Type "hh --picker-empty-choices keep"
Sleep 1100ms
Enter
Sleep 3400ms
Type "prod platform_version:"
Sleep 1800ms
Tab
Sleep 7900ms
Ctrl+C
Sleep 1100ms
