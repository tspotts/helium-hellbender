# Setting flags: the config file holds only Sources, and each run changes how
# hh looks with flags alone. Regenerate with `make demos`.
Output docs/assets/demos/flag_overrides.gif
Source scripts/demo/settings.tape
Set Width 1300
Set Height 620
Source scripts/demo/prelude.tape

Type "cat $HH_CONFIG"
Enter
Sleep 4500ms
Type "clear"
Enter

Type "hh --picker-layout side-by-side --tile-flow columns web-01.prod"
Sleep 1200ms
Enter
Sleep 5250ms
Escape
Sleep 450ms
Type "clear"
Enter

Type "hh --picker-layout stacked --picker-highlight shuriken web prod"
Sleep 1200ms
Enter
Sleep 5250ms
Escape
Sleep 750ms
