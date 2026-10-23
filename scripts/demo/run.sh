#!/usr/bin/env bash
# Rewrites every demo GIF. Run through `make demos`; needs vhs (ffmpeg, ttyd).
# usage: scripts/demo/run.sh [TAPE.tape... | highlights]
#   default: docs/assets/demos/*.tape, then the Highlight gallery (highlights),
#   one image per picker_highlight style from scripts/demo/highlight.tape.tmpl.
# DEMO_STYLES limits the gallery to some styles; DEMO_STYLE_MAX_BYTES caps each image.
# DEMO_JOBS is how many gallery images render at once (default half the cores, at
# most 4; 1 is serial); DEMO_OUT_DIR is where they go (default docs/assets/demos/highlight).
# Refuses to run without HH_DEMOS=1 (`make demos` sets it), and refuses a DEMO_DIR it did not make.
# VHS names the vhs binary; DEMO_DIR is the scratch dir (default /tmp/hh-demo); DEMO_MAX_BYTES is the per-GIF size cap.
#
# Adding a demo: drop NAME.tape in docs/assets/demos/ (see teaser.tape for the
# two Source lines) and run `make demos`. No script or Makefile edit needed.
# A demo shows its Setting as a flag (`hh --picker-layout side-by-side`) over
# the one unchanged demo config, the Highlight gallery below included. A tape
# that needs another config (exclude_hosts.tape) writes its own copy and a
# private XDG_CACHE_HOME, so no demo changes what the next one sees.
# The fake knife waits DEMO_KNIFE_DELAY seconds (sync_progress.tape sets it).
# Pacing is shared: scripts/demo/settings.tape sets TypingSpeed 200ms and each
# tape's Sleeps allow for it. The gallery's animations run at real speed (they
# must match a real terminal); only its typing is slowed.
set -euo pipefail

if [[ "${HH_DEMOS:-}" != "1" ]]; then
  echo "HH_DEMOS=1 is not set; refusing to run (it deletes DEMO_DIR). Use make demos." >&2
  exit 1
fi

vhs="${VHS:-vhs}"
max="${DEMO_MAX_BYTES:-1500000}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

command -v "$vhs" >/dev/null || { echo "vhs not found: brew install vhs (it needs ffmpeg and ttyd)" >&2; exit 1; }

# A short fixed path: inventory Scopes are file paths and show in the tiles.
scratch="${DEMO_DIR:-/tmp/hh-demo}"
# DEMO_DIR is deleted and rebuilt, so only a dir this script made (it holds the
# marker file) or an empty one qualifies; anything else is someone's data.
marker=.hh-demo-scratch
if [[ -e "$scratch" ]]; then
  if [[ ! -d "$scratch" ]] || { [[ ! -f "$scratch/$marker" ]] && [[ -n "$(ls -A "$scratch")" ]]; }; then
    echo "DEMO_DIR=$scratch is not a demo scratch dir (no $marker, not empty); refusing to delete it" >&2
    exit 1
  fi
fi
rm -rf "$scratch"
mkdir -p "$scratch"
touch "$scratch/$marker"
trap 'kill $(jobs -p) 2>/dev/null || true; rm -rf "$scratch"' EXIT

# The normal build, not the hhtest one: the demo shows what ships.
CGO_ENABLED=0 go build -o "$scratch/hh" ./cmd/hh
eval "$(scripts/demo/env.sh "$scratch/env" "$scratch/hh")"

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
#
# The styles share nothing mutable (the style is a flag, the demo config and
# Cache are only read, each style has its own tape and image), so up to
# DEMO_JOBS of them render at once: default half the cores, at most 4, and
# DEMO_JOBS=1 renders one at a time. Each job's report is printed in style
# order when all are done. The tapes above stay serial: sync_progress writes
# the shared Cache. The animations run at real speed, so more jobs than the
# machine can keep up with drop frames; lower DEMO_JOBS if an image looks off.
if [[ "$gallery" -eq 1 ]]; then
  style_max="${DEMO_STYLE_MAX_BYTES:-150000}"
  outdir="${DEMO_OUT_DIR:-docs/assets/demos/highlight}"
  mkdir -p "$outdir"
  ncpu="$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)"
  jobs_max="${DEMO_JOBS:-$((ncpu / 2 < 4 ? ncpu / 2 : 4))}"
  [[ "$jobs_max" -ge 1 ]] || jobs_max=1

  # render_style STYLE MOTION: renders one image and prints its report.
  render_style() {
    local style="$1" motion="$2" img out_line shot_line tape line size
    if [[ "$motion" == animated ]]; then
      img="$outdir/$style.gif"; out_line="Output \"$img\""; shot_line=""
    else
      img="$outdir/$style.png"; out_line="Output \"$scratch/$style.gif\""; shot_line="Screenshot \"$img\""
    fi
    echo "== highlight $style ($motion)"
    # The style is a --picker-highlight flag typed in the tape; the demo config
    # is not touched.
    tape="$scratch/highlight-$style.tape"
    while IFS= read -r line; do
      case "$line" in
        @OUTPUT@) printf '%s\n' "$out_line" ;;
        @SHOT@) [[ -n "$shot_line" ]] && printf '%s\n' "$shot_line" ;;
        *) printf '%s\n' "${line//@STYLE@/$style}" ;;
      esac
    done <scripts/demo/highlight.tape.tmpl >"$tape"
    "$vhs" "$tape" </dev/null || return 1
    size="$(wc -c <"$img" | tr -d ' ')"
    echo "   $img: $size bytes"
    if [[ "$size" -gt "$style_max" ]]; then
      echo "$img is $size bytes, over the $style_max cap; shorten scripts/demo/highlight.tape.tmpl or lower its size" >&2
      return 1
    fi
  }

  styles=()
  pids=()
  while read -r style motion; do
    if [[ -n "${DEMO_STYLES:-}" && " $DEMO_STYLES " != *" $style "* ]]; then continue; fi
    while [[ "$(jobs -rp | wc -l | tr -d ' ')" -ge "$jobs_max" ]]; do sleep 0.2; done
    render_style "$style" "$motion" >"$scratch/$style.log" 2>&1 </dev/null &
    styles+=("$style")
    pids+=("$!")
  done < <("$scratch/hh" __highlights)

  failed=0
  for ((i = 0; i < ${#pids[@]}; i++)); do
    wait "${pids[$i]}" || failed=1
    cat "$scratch/${styles[$i]}.log"
  done
  [[ "$failed" -eq 0 ]] || exit 1
fi
