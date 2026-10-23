# The Stale warning: with --stale-after=1s the Cache is Stale a second after a
# Sync, so a search warns on stderr; --no-warn-stale silences it. Regenerate
# with `make demos`.
Output docs/assets/demos/stale_warning.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

Type "hh search web-01.prod"
Sleep 1100ms
Enter
Sleep 4500ms

# Hidden: let the 1s pass, so the demo does not depend on typing speed.
Hide
Sleep 2250ms
Show
Type "hh --stale-after=1s search web-01.prod"
Sleep 1100ms
Enter
Sleep 7900ms

Type "hh --stale-after=1s --no-warn-stale search web-01.prod"
Sleep 1100ms
Enter
Sleep 7900ms
