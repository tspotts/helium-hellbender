# Tab completion with picker_autocomplete: keys, then values with counts that
# follow the rest of the Query, then the same Query with the setting off.
# Regenerate with `make demos`.
Output docs/assets/demos/picker_autocomplete.gif
Source scripts/demo/settings.tape

# Before the prelude: vhs only reads Set as a setting up to the first command
# that types.
Set Height 620
Source scripts/demo/prelude.tape

# Hidden: two copies of the demo config, one line apart.
Hide
Type "cd; for v in on off; do { cat $HH_CONFIG; echo [settings]; echo picker_autocomplete = $(test $v = on && echo true || echo false); } > $v.toml; done"
Enter
Type "clear"
Enter
Show

# On: Tab on an empty Query offers every key; Down previews a choice.
Type "tail -2 on.toml"
Enter
Sleep 1s
Type "hh --config on.toml"
Enter
Sleep 1500ms
Tab
Sleep 2s
Down
Sleep 800ms
Down
Sleep 1500ms
Escape
Sleep 300ms

# A key, then its values with counts for the whole fleet.
Type "region:"
Sleep 500ms
Tab
Sleep 2s
Down
Sleep 2s
Escape
Sleep 300ms
Ctrl+U
Sleep 500ms

# Narrowed first: the same key now counts only the prod Hosts.
Type "policy_group:prod region:"
Sleep 500ms
Tab
Sleep 3s
Down
Sleep 2s
Escape
Sleep 300ms
Escape
Sleep 500ms

# Off: the same Query, Tab opens nothing.
Type "tail -2 off.toml"
Enter
Sleep 1s
Type "hh --config off.toml"
Enter
Sleep 1500ms
Type "policy_group:prod region:"
Sleep 500ms
Tab
Sleep 2500ms
Escape
