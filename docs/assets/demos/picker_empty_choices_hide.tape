# picker_empty_choices "hide": the Empty Choice 18.04 of
# `prod platform_version:` is left out. A second Query, `app canary:`, has only
# empty choices, so the box does not open. One of three per-value demos (dim,
# hide, keep) that docs/ui.md shows side by side. Regenerate with `make demos`.
Output docs/assets/demos/picker_empty_choices_hide.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

Type "hh --picker-empty-choices hide"
Sleep 1100ms
Enter
Sleep 3400ms
Type "prod platform_version:"
Sleep 1800ms
Tab
Sleep 7900ms
# Every choice empty: only the web Hosts have canary, `app` keeps none of them,
# so under hide there is nothing to offer and Tab opens no box.
Ctrl+U
Sleep 700ms
Type "app canary:"
Sleep 1800ms
Tab
Sleep 5600ms
Ctrl+C
Sleep 1100ms
