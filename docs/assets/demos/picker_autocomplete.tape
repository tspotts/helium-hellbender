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
Sleep 1100ms
Enter
Sleep 3400ms
Tab
Sleep 4500ms
Down
Sleep 1800ms
Down
Sleep 3400ms
Escape
Sleep 700ms

# A key, then its values with counts for the whole fleet.
Type "region:"
Sleep 1100ms
Tab
Sleep 4500ms
Down
Sleep 4500ms
Escape
Sleep 700ms
Ctrl+U
Sleep 1100ms

# Narrowed first: the same key now counts only the prod Hosts.
Type "policy_group:prod region:"
Sleep 1100ms
Tab
Sleep 6750ms
Down
Sleep 4500ms
Escape
Sleep 700ms
Escape
Sleep 1100ms

# Off: the same Query, Tab opens nothing.
Type "hh --no-picker-autocomplete"
Sleep 1100ms
Enter
Sleep 3400ms
Type "policy_group:prod region:"
Sleep 1100ms
Tab
Sleep 5600ms
Escape
