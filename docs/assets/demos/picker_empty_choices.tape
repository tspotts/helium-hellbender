# picker_empty_choices: one Query, three values. `prod platform_version:` has
# an Empty Choice (18.04: only lab Hosts run it, none are prod). Faint under
# "dim", absent under "hide", normal under "keep". Under hide a second Query,
# `app canary:`, has only empty choices, so the box does not open.
# Each run is `hh --picker-empty-choices VALUE` over the unchanged config.
# Regenerate with `make demos`.
Output docs/assets/demos/picker_empty_choices.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

Type "hh --picker-empty-choices dim"
Sleep 750ms
Enter
Sleep 2250ms
Type "prod platform_version:"
Sleep 1200ms
Tab
Sleep 5250ms
Ctrl+C
Sleep 450ms
Type "clear"
Enter

Type "hh --picker-empty-choices hide"
Sleep 750ms
Enter
Sleep 2250ms
Type "prod platform_version:"
Sleep 1200ms
Tab
Sleep 5250ms
# Every choice empty: only the web Hosts have canary, `app` keeps none of them,
# so under hide there is nothing to offer and Tab opens no box.
Ctrl+U
Sleep 450ms
Type "app canary:"
Sleep 1200ms
Tab
Sleep 3750ms
Ctrl+C
Sleep 450ms
Type "clear"
Enter

Type "hh --picker-empty-choices keep"
Sleep 750ms
Enter
Sleep 2250ms
Type "prod platform_version:"
Sleep 1200ms
Tab
Sleep 5250ms
Ctrl+C
Sleep 750ms
