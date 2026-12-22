# Ctrl-O (or F3: vhs cannot press F-keys) prints the Search command for the
# Query typed so far; then `hh search` pipes its Names list into another program. Regenerate with `just demos "search_command"`.
Output docs/assets/demos/search_command.gif
Source scripts/demo/settings.tape

# Before the prelude: vhs only reads Set as a setting up to the first command
# that types.
Set Height 520
Source scripts/demo/prelude.tape

# Narrow in the Picker, then leave with Ctrl-O instead of Enter.
Type "hh"
Sleep 1100ms
Enter
Sleep 3400ms
Type "policy_group:prod !web"
Sleep 3400ms
Ctrl+O
Sleep 3400ms

# Run what it printed; the names pipe into wc.
Type "hh search policy_group:prod '!web'"
Sleep 1100ms
Enter
Sleep 3400ms
Type "hh search policy_group:prod '!web' | wc -l"
Sleep 1100ms
Enter
Sleep 3400ms
