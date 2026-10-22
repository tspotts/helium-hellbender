# tile_flow: one host seen by many Sources, drawn in each of the three flows.
# Each run is preceded by its config line. Regenerate with `make demos`.
Output docs/assets/demos/tile_flow.gif
Source scripts/demo/settings.tape
Set Height 860
Source scripts/demo/prelude.tape

# Hidden: define `cfg LINE`, which writes LINE under [settings] on top of the
# demo config (kept as config.toml.base).
Hide
Type "source scripts/demo/tile_flow_cfg.sh"
Enter
Type "clear"
Enter
Show

Type `cfg 'tile_flow = "strips"'`
Sleep 800ms
Enter
Type "hh"
Enter
Sleep 800ms
Type "mesh-01"
Sleep 3500ms
Escape
Sleep 300ms
Type "clear"
Enter

Type `cfg 'tile_flow = "columns"'`
Sleep 800ms
Enter
Type "hh"
Enter
Sleep 800ms
Type "mesh-01"
Sleep 3500ms
Escape
Sleep 300ms
Type "clear"
Enter

Type `cfg 'tile_flow = "packed-columns"'`
Sleep 800ms
Enter
Type "hh"
Enter
Sleep 800ms
Type "mesh-01"
Sleep 3500ms
Escape
Sleep 300ms
