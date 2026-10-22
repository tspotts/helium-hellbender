#!/usr/bin/env bash
# Rewrites every demo GIF. Run through `make demos`; needs vhs (ffmpeg, ttyd).
# usage: scripts/demo/run.sh [TAPE.tape... | highlights]
#   default: docs/assets/demos/*.tape, then the Highlight gallery (highlights),
#   one image per picker_highlight style from scripts/demo/highlight.tape.tmpl.
# DEMO_STYLES limits the gallery to some styles; DEMO_STYLE_MAX_BYTES caps each image.
# VHS names the vhs binary; DEMO_DIR is the scratch dir (default /tmp/hh-demo); DEMO_MAX_BYTES is the per-GIF size cap.
#
# Adding a demo: drop NAME.tape in docs/assets/demos/ (see teaser.tape for the
# two Source lines) and run `make demos`. No script or Makefile edit needed.
set -euo pipefail

vhs="${VHS:-vhs}"
max="${DEMO_MAX_BYTES:-1500000}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

command -v "$vhs" >/dev/null || { echo "vhs not found: brew install vhs (it needs ffmpeg and ttyd)" >&2; exit 1; }

# A short fixed path: inventory Scopes are file paths and show in the tiles.
scratch="${DEMO_DIR:-/tmp/hh-demo}"
rm -rf "$scratch"
mkdir -p "$scratch"
trap 'rm -rf "$scratch"' EXIT

# The normal build, not the hhtest one: the demo shows what ships.
CGO_ENABLED=0 go build -o "$scratch/hh" ./cmd/hh
eval "$(scripts/demo/env.sh "$scratch/env" "$scratch/hh")"
# The pristine demo config, before any tape rewrites it; the gallery builds on it.
cp "$HH_CONFIG" "$scratch/base.toml"

gallery=0
if [[ $# -gt 0 ]]; then
  tapes=()
  for arg in "$@"; do
    if [[ "$arg" == highlights ]]; then gallery=1; else tapes+=("$arg"); fi
  done
else
  tapes=(docs/assets/demos/*.tape)
  gallery=1
fi

for tape in "${tapes[@]}"; do
  echo "== $tape"
  "$vhs" "$tape"
  gif="${tape%.tape}.gif"
  size="$(wc -c <"$gif" | tr -d ' ')"
  echo "   $gif: $size bytes"
  if [[ "$size" -gt "$max" ]]; then
    echo "$gif is $size bytes, over the $max cap; shorten the tape or lower the size in scripts/demo/settings.tape" >&2
    exit 1
  fi
done

# Highlight gallery: scripts/demo/highlight.tape.tmpl once per picker_highlight
# style. `hh __highlights` (the code's own list) gives "NAME static|animated":
# a static style gets a PNG still, an animated one a GIF. DEMO_STYLES (space
# separated names) limits the run; DEMO_STYLE_MAX_BYTES caps each image.
if [[ "$gallery" -eq 1 ]]; then
  style_max="${DEMO_STYLE_MAX_BYTES:-150000}"
  outdir=docs/assets/demos/highlight
  mkdir -p "$outdir"
  while read -r style motion; do
    if [[ -n "${DEMO_STYLES:-}" && " $DEMO_STYLES " != *" $style "* ]]; then continue; fi
    if [[ "$motion" == animated ]]; then
      img="$outdir/$style.gif"; out_line="Output \"$img\""; shot_line=""
    else
      img="$outdir/$style.png"; out_line="Output \"$scratch/$style.gif\""; shot_line="Screenshot \"$img\""
    fi
    echo "== highlight $style ($motion)"
    # picker_highlight lives in [settings]: add the key to the demo config's
    # table if it has one, else put a new table first.
    if grep -q '^\[settings\]' "$scratch/base.toml"; then
      awk -v s="$style" '{ print } /^\[settings\]/ { printf "picker_highlight = \"%s\"\n", s }' "$scratch/base.toml" >"$HH_CONFIG"
    else
      { printf '[settings]\npicker_highlight = "%s"\n\n' "$style"; cat "$scratch/base.toml"; } >"$HH_CONFIG"
    fi
    tape="$scratch/highlight-$style.tape"
    while IFS= read -r line; do
      case "$line" in
        @OUTPUT@) printf '%s\n' "$out_line" ;;
        @SHOT@) [[ -n "$shot_line" ]] && printf '%s\n' "$shot_line" ;;
        *) printf '%s\n' "$line" ;;
      esac
    done <scripts/demo/highlight.tape.tmpl >"$tape"
    "$vhs" "$tape" </dev/null
    size="$(wc -c <"$img" | tr -d ' ')"
    echo "   $img: $size bytes"
    if [[ "$size" -gt "$style_max" ]]; then
      echo "$img is $size bytes, over the $style_max cap; shorten scripts/demo/highlight.tape.tmpl or lower its size" >&2
      exit 1
    fi
  done < <("$scratch/hh" __highlights)
fi
