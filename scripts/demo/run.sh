#!/usr/bin/env bash
# Rewrites every demo GIF. Run through `make demos`; needs vhs (ffmpeg, ttyd).
# usage: scripts/demo/run.sh [TAPE.tape...]   (default: docs/assets/demos/*.tape)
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

if [[ $# -gt 0 ]]; then tapes=("$@"); else tapes=(docs/assets/demos/*.tape); fi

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
