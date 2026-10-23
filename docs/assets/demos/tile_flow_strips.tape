# tile_flow "strips": Tile strips whose tiles share a height. One of three
# per-value demos (strips, columns, packed-columns) that docs/ui.md shows side
# by side, on the same host and terminal. Regenerate with `make demos`.
Output docs/assets/demos/tile_flow_strips.gif
Source scripts/demo/settings.tape
Set Height 860
Source scripts/demo/prelude.tape

Type "hh --tile-flow strips"
Sleep 1800ms
Enter
Sleep 1800ms
Type "mesh-01"
Sleep 7900ms
Escape
Sleep 700ms
