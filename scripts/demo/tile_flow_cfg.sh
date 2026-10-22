# shellcheck shell=bash
# Sourced (hidden) by docs/assets/demos/tile_flow.tape. Defines `cfg LINE`:
# rewrites the demo config as a [settings] table holding LINE, followed by the
# original config, so the tape can show the one config line it is changing.
cp "$HH_CONFIG" "$HH_CONFIG.base"
cfg() {
  { printf '[settings]\n%s\n' "$1"; cat "$HH_CONFIG.base"; } >"$HH_CONFIG"
}
