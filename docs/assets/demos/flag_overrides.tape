# Setting flags: the config file holds only Sources, and each run changes how
# hh looks with flags alone. Regenerate with `make demos`.
Output docs/assets/demos/flag_overrides.gif
Source scripts/demo/settings.tape
Set Width 1300
Set Height 620
Source scripts/demo/prelude.tape

Type "cat $HH_CONFIG"
Enter
Sleep 6750ms
Type "clear"
Enter

Type "hh --picker-layout side-by-side --tile-flow columns"
Sleep 1800ms
Enter
Sleep 1800ms
Type "web-01.prod"
Sleep 7900ms
Escape
Sleep 1100ms
Type "clear"
Enter

Type "hh --picker-layout stacked --picker-highlight shuriken web prod"
Sleep 1800ms
Enter
Sleep 7900ms
Escape
Sleep 1100ms
