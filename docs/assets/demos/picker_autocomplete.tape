# Tab completion with picker_autocomplete: keys, then values with counts that
# follow the rest of the Query, then the same Query with --no-picker-autocomplete.
# Regenerate with `make demos`.
Output docs/assets/demos/picker_autocomplete.gif
Source scripts/demo/settings.tape

# Before the prelude: vhs only reads Set as a setting up to the first command
# that types.
Set Height 620
Source scripts/demo/prelude.tape

# On: Tab on an empty Query offers every key; Down previews a choice.
Type "hh --picker-autocomplete"
Sleep 750ms
Enter
Sleep 2250ms
Tab
Sleep 3s
Down
Sleep 1200ms
Down
Sleep 2250ms
Escape
Sleep 450ms

# A key, then its values with counts for the whole fleet.
Type "region:"
Sleep 750ms
Tab
Sleep 3s
Down
Sleep 3s
Escape
Sleep 450ms
Ctrl+U
Sleep 750ms

# Narrowed first: the same key now counts only the prod Hosts.
Type "policy_group:prod region:"
Sleep 750ms
Tab
Sleep 4500ms
Down
Sleep 3s
Escape
Sleep 450ms
Escape
Sleep 750ms

# Off: the same Query, Tab opens nothing.
Type "hh --no-picker-autocomplete"
Sleep 750ms
Enter
Sleep 2250ms
Type "policy_group:prod region:"
Sleep 750ms
Tab
Sleep 3750ms
Escape
