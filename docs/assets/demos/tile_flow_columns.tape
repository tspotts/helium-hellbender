# tile_flow "columns": every tile at the size it needs, in Tile columns filled
# in tile order. One of three per-value demos (strips, columns, packed-columns)
# that docs/ui.md shows side by side, on the same host and terminal.
# Regenerate with `make demos`.
Output docs/assets/demos/tile_flow_columns.gif
Source scripts/demo/settings.tape
Set Height 860
Source scripts/demo/prelude.tape

Type "hh --tile-flow columns"
Sleep 1800ms
Enter
Sleep 1800ms
Type "mesh-01"
Sleep 7900ms
Escape
Sleep 700ms
