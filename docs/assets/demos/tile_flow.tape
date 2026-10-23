# tile_flow: one host seen by many Sources, drawn in each of the three flows.
# Each run is `hh --tile-flow NAME` over the unchanged config.
# Regenerate with `make demos`.
Output docs/assets/demos/tile_flow.gif
Source scripts/demo/settings.tape
Set Height 860
Source scripts/demo/prelude.tape

Type "hh --tile-flow strips"
Sleep 1200ms
Enter
Sleep 1200ms
Type "mesh-01"
Sleep 5250ms
Escape
Sleep 450ms
Type "clear"
Enter

Type "hh --tile-flow columns"
Sleep 1200ms
Enter
Sleep 1200ms
Type "mesh-01"
Sleep 5250ms
Escape
Sleep 450ms
Type "clear"
Enter

Type "hh --tile-flow packed-columns"
Sleep 1200ms
Enter
Sleep 1200ms
Type "mesh-01"
Sleep 5250ms
Escape
Sleep 450ms
