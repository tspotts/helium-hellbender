# picker_empty_choices: one Query, three values. `prod platform_version:` has
# an Empty Choice (18.04: only lab Hosts run it, none are prod). Faint under
# "dim", absent under "hide", normal under "keep". Under hide a second Query,
# `app canary:`, has only empty choices, so the box does not open.
# Regenerate with `make demos`.
Output docs/assets/demos/picker_empty_choices.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

# Hidden: `setcfg LINE` writes a [settings] table holding LINE, then the Sources,
# and echoes it, so the viewer sees the exact line in effect.
Hide
Type `cp "$HH_CONFIG" "$HOME/base.toml"`
Enter
Type `setcfg() { printf "[settings]\n%s\n\n" "$1" > "$HH_CONFIG"; cat "$HOME/base.toml" >> "$HH_CONFIG"; printf "[settings]\n%s\n" "$1"; }`
Enter
Type "clear"
Enter
Show

Type `setcfg 'picker_empty_choices = "dim"'`
Enter
Sleep 1500ms
Type "hh"
Enter
Sleep 1500ms
Type "prod platform_version:"
Sleep 800ms
Tab
Sleep 3500ms
Ctrl+C
Sleep 300ms
Type "clear"
Enter

Type `setcfg 'picker_empty_choices = "hide"'`
Enter
Sleep 1500ms
Type "hh"
Enter
Sleep 1500ms
Type "prod platform_version:"
Sleep 800ms
Tab
Sleep 3500ms
# Every choice empty: only the web Hosts have canary, `app` keeps none of them,
# so under hide there is nothing to offer and Tab opens no box.
Ctrl+U
Sleep 300ms
Type "app canary:"
Sleep 800ms
Tab
Sleep 2500ms
Ctrl+C
Sleep 300ms
Type "clear"
Enter

Type `setcfg 'picker_empty_choices = "keep"'`
Enter
Sleep 1500ms
Type "hh"
Enter
Sleep 1500ms
Type "prod platform_version:"
Sleep 800ms
Tab
Sleep 3500ms
Ctrl+C
Sleep 500ms
