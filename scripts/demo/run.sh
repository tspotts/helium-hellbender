#!/usr/bin/env bash
# Rewrites every demo GIF. Run through `just demos`; needs vhs (ffmpeg, ttyd).
# usage: scripts/demo/run.sh [TAPE.tape... | highlights]
#   default: docs/assets/demos/*.tape, then the Highlight gallery (highlights),
#   one image per picker_highlight style from scripts/demo/highlight.tape.tmpl.
# Tapes and gallery styles are one queue of recordings, longest first, and
# DEMO_JOBS of them record at once (default half the cores, at most 6; 1 is
# serial). Each job has its own copy of the Cache and State dirs. A job's report
# prints when it finishes; after a failure no new job starts, the running ones
# finish and the run fails.
# DEMO_OUT_DIR is where the images go (default docs/assets/demos; the gallery
# goes in its highlight/ subdir); a tape's own Output line only names the file.
# A recording whose inputs did not change is skipped: its tape (or the gallery
# template and style), the shared settings and prelude, env.sh, the fleet and
# fakes, the size caps and the built hh are hashed into a stamp in DEMO_STAMP_DIR
# (default .cache/demos, untracked), written when the job succeeds. A missing
# image is recorded again too. DEMO_FORCE=1 records everything (just demos-all).
# DEMO_STYLES limits the gallery to some styles; DEMO_STYLE_MAX_BYTES caps each image.
# DEMO_ONLY="melt drip" (just demos "melt drip") records just the named
# tapes and gallery styles, whatever the stamps say, prints the rest as skipped,
# and fails on an unknown name before recording. It cannot be combined with tape
# arguments or DEMO_STYLES.
# Refuses to run without HH_DEMOS=1 (`just demos` sets it), and refuses a DEMO_DIR it did not make.
# VHS names the vhs binary; DEMO_DIR is the scratch dir (default /tmp/hh-demo); DEMO_MAX_BYTES is the per-GIF size cap.
#
# Adding a demo: drop NAME.tape in docs/assets/demos/ (see teaser.tape for the
# two Source lines) and run `just demos`. No script or justfile edit needed.
# A demo shows its Setting as a flag (`hh --picker-layout side-by-side`) over
# the one unchanged demo config, the Highlight gallery below included. A tape
# that needs another config (exclude_hosts.tape) writes its own copy and a
# private XDG_CACHE_HOME, so no demo changes what the next one sees.
# The demo Chef server waits DEMO_CHEF_DELAY seconds (sync_progress.tape sets it).
# Pacing is shared: scripts/demo/settings.tape sets TypingSpeed 200ms and each
# tape's Sleeps allow for it. The gallery's animations run at real speed (they
# must match a real terminal); only its typing is slowed.
set -euo pipefail

if [[ "${HH_DEMOS:-}" != "1" ]]; then
  echo "HH_DEMOS=1 is not set; refusing to run (it deletes DEMO_DIR). Use just demos." >&2
  exit 1
fi

vhs="${VHS:-vhs}"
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

# The shipped build plus the hhtest tag, which honours HH_GCP_ENDPOINT so the
# GCP Source can reach the demo GCP server (the tag has a second hook,
# HH_EXEC_KILL_AFTER, which a demo does not use).
CGO_ENABLED=0 go build -tags hhtest -o "$scratch/hh" ./cmd/hh
eval "$(scripts/demo/env.sh "$scratch/env" "$scratch/hh")"

gallery=0
tapes=()
# DEMO_ONLY: the names to record, commas or spaces between them. Empty is off.
only_names=()
only_list="${DEMO_ONLY:-}"
read -ra only_names <<<"${only_list//,/ }" || true
only=""
[[ "${#only_names[@]}" -eq 0 ]] || only=" ${only_names[*]} "
if [[ -n "$only" && ( $# -gt 0 || -n "${DEMO_STYLES:-}" ) ]]; then
  echo "DEMO_ONLY already says what to record; do not combine it with tape arguments or DEMO_STYLES" >&2
  exit 1
fi
if [[ -n "$only" ]]; then
  tapes=(docs/assets/demos/*.tape)
  gallery=1
elif [[ $# -gt 0 ]]; then
  for arg in "$@"; do
    if [[ "$arg" == highlights ]]; then gallery=1; else tapes+=("$arg"); fi
  done
else
  tapes=(docs/assets/demos/*.tape)
  gallery=1
fi

max="${DEMO_MAX_BYTES:-1500000}"
style_max="${DEMO_STYLE_MAX_BYTES:-512000}"
outdir="${DEMO_OUT_DIR:-docs/assets/demos}"
galdir="$outdir/highlight"
mkdir -p "$outdir"
stamps="${DEMO_STAMP_DIR:-.cache/demos}"
mkdir -p "$stamps"

# Every recording is a job in one queue, longest first so the slowest tapes
# start at once and the short ones fill the gaps. DEMO_JOBS of them run at
# once: default half the cores, at most 6, and DEMO_JOBS=1 is serial. The
# animations run at real speed, so more jobs than the machine can keep up with
# drop frames; lower DEMO_JOBS if an image looks off.
ncpu="$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)"
jobs_max="${DEMO_JOBS:-$((ncpu / 2 < 6 ? ncpu / 2 : 6))}"
[[ "$jobs_max" -ge 1 ]] || jobs_max=1

# The expected seconds a tape takes, from a timed run; only the order depends
# on it. A tape not listed here is a middling one.
tape_weight() {
  case "$1" in
    picker_autocomplete) echo 113 ;;
    exclude_hosts) echo 106 ;;
    flag_overrides) echo 91 ;;
    picker_layout_auto) echo 77 ;;
    stale_warning) echo 68 ;;
    *) echo 40 ;;
  esac
}

# Jobs share nothing mutable: each runs with its own copy of the Cache and
# State dirs (sync_progress runs `hh sync`, which writes the Cache), and has its
# own tape and image. HOME, the config and the fleet are only read.
base_cache="$XDG_CACHE_HOME"
base_state="$XDG_STATE_HOME"
mkdir -p "$scratch/jobs" "$scratch/tapes"

# isolate NAME: points this job's XDG dirs at fresh copies of the demo ones.
isolate() {
  local d="$scratch/jobs/$1"
  mkdir -p "$d"
  cp -R "$base_cache" "$d/cache"
  cp -R "$base_state" "$d/state"
  export XDG_CACHE_HOME="$d/cache" XDG_STATE_HOME="$d/state"
}

# tape_img TAPE: the image the tape's Output line names, moved into $outdir.
tape_img() {
  awk -v d="$outdir" '/^Output[ \t]/ { n = $2; gsub(/"/, "", n); sub(/.*\//, "", n); print d "/" n; exit }' "$1"
}

# style_img STYLE MOTION: the gallery image of a style.
style_img() {
  if [[ "$2" == animated ]]; then echo "$galdir/$1.gif"; else echo "$galdir/$1.png"; fi
}

# shared_hash: everything every recording depends on besides its own tape.
shared_hash() {
  {
    echo "$max $style_max $outdir"
    cat scripts/demo/settings.tape scripts/demo/prelude.tape scripts/demo/env.sh \
      scripts/demo/fleet.sh scripts/demo/fleet.tsv scripts/demo/bin/* scripts/demo/chef/*.go scripts/demo/gcp/*.go scripts/demo/relbase/*.go \
      internal/chef/fakechef/*.go "$scratch/hh"
  } | shasum -a 256 | cut -d' ' -f1
}

# job_hash INPUT...: the stamp of a recording, from the shared hash and its own
# inputs: files are read, anything else is taken as given.
job_hash() {
  local x
  {
    echo "$shared"
    for x in "$@"; do if [[ -f "$x" ]]; then cat "$x"; else echo "$x"; fi; done
  } | shasum -a 256 | cut -d' ' -f1
}

# unchanged ID HASH IMG: true when ID was recorded with exactly these inputs and
# its image is still there.
unchanged() {
  [[ -z "$only" && "${DEMO_FORCE:-}" != 1 && -f "$3" && "$(cat "$stamps/$1" 2>/dev/null)" == "$2" ]]
}

# check_size IMG CAP: fails when the image is over the cap.
check_size() {
  local size
  size="$(wc -c <"$1" | tr -d ' ')"
  echo "   $1: $size bytes"
  if [[ "$size" -gt "$2" ]]; then
    echo "$1 is $size bytes, over the $2 cap; $3" >&2
    return 1
  fi
}

# run_tape TAPE: records one tape. vhs gets a scratch copy of it whose Output
# lines point into $outdir, so DEMO_OUT_DIR moves every image (the Source lines
# are relative to the repo root, where vhs runs).
run_tape() {
  local tape="$1" name copy img
  name="$(basename "$tape" .tape)"
  echo "== $tape"
  copy="$scratch/tapes/$name.tape"
  awk -v d="$outdir" '/^Output[ \t]/ { n = $2; gsub(/"/, "", n); sub(/.*\//, "", n); print "Output \"" d "/" n "\""; next } { print }' "$tape" >"$copy"
  img="$(awk -F'"' '/^Output "/ { print $2; exit }' "$copy")"
  [[ -n "$img" ]] || { echo "$tape has no Output line" >&2; return 1; }
  isolate "tape-$name"
  "$vhs" "$copy" </dev/null || return 1
  check_size "$img" "$max" "shorten the tape or lower the size in scripts/demo/settings.tape"
}

# run_style STYLE "MOTION HOLD": renders one Highlight gallery image from
# scripts/demo/highlight.tape.tmpl. `hh __highlights` (the code's own list)
# gives "NAME static" or "NAME animated SECONDS": a static style gets a PNG
# still, an animated one a GIF that plays SECONDS (the @HOLD@ of the template).
# The style is a --picker-highlight flag typed in the tape; the demo config is
# not touched.
run_style() {
  local style="$1" motion="${2%% *}" hold="${2#* }" img out_line shot_line tape line
  if [[ "$motion" == animated ]]; then
    img="$galdir/$style.gif"; out_line="Output \"$img\""; shot_line=""
  else
    img="$galdir/$style.png"; out_line="Output \"$scratch/$style.gif\""; shot_line="Screenshot \"$img\""
  fi
  echo "== highlight $style ($motion)"
  tape="$scratch/tapes/highlight-$style.tape"
  while IFS= read -r line; do
    case "$line" in
      @OUTPUT@) printf '%s\n' "$out_line" ;;
      @SHOT@) [[ -n "$shot_line" ]] && printf '%s\n' "$shot_line" ;;
      *) line="${line//@STYLE@/$style}"; printf '%s\n' "${line//@HOLD@/$hold}" ;;
    esac
  done <scripts/demo/highlight.tape.tmpl >"$tape"
  isolate "style-$style"
  "$vhs" "$tape" </dev/null || return 1
  check_size "$img" "$style_max" "shorten scripts/demo/highlight.tape.tmpl or lower its size"
}

# skipped_by_only NAME LABEL: true, after printing LABEL as skipped, when
# DEMO_ONLY is set and does not name NAME.
skipped_by_only() {
  [[ -n "$only" && "$only" != *" $1 "* ]] && { echo "== $2: not selected, skipped"; return 0; }
  return 1
}

# The gallery's "NAME static|animated" lines, from the code's own list.
highlight_list="$("$scratch/hh" __highlights)"

# DEMO_ONLY must name only tapes and gallery styles that exist; check before
# anything records, so a typo costs nothing.
if [[ -n "$only" ]]; then
  known=" "
  for tape in docs/assets/demos/*.tape; do known="$known$(basename "$tape" .tape) "; done
  while read -r style _; do known="$known$style "; done <<<"$highlight_list"
  for name in "${only_names[@]}"; do
    [[ "$known" == *" $name "* ]] || { echo "DEMO_ONLY: unknown name \"$name\" (a tape in docs/assets/demos or a gallery style)" >&2; exit 1; }
  done
fi

# The queue: "weight position hash kind name arg" lines, sorted heaviest first.
# A recording that is unchanged (see the header) or not named by DEMO_ONLY is
# reported and left out.
shared="$(shared_hash)"
queue="$scratch/queue"
: >"$queue"
pos=0
for tape in ${tapes[@]+"${tapes[@]}"}; do
  name="$(basename "$tape" .tape)"
  if skipped_by_only "$name" "$tape"; then continue; fi
  hash="$(job_hash "$tape")"
  if unchanged "tape-$name" "$hash" "$(tape_img "$tape")"; then echo "== $tape: unchanged, skipped"; continue; fi
  pos=$((pos + 1))
  printf '%s %s %s tape %s %s\n' "$(tape_weight "$name")" "$pos" "$hash" "$name" "$tape" >>"$queue"
done
if [[ "$gallery" -eq 1 ]]; then
  mkdir -p "$galdir"
  while read -r style motion hold; do
    if [[ -n "${DEMO_STYLES:-}" && " $DEMO_STYLES " != *" $style "* ]]; then continue; fi
    if skipped_by_only "$style" "highlight $style ($motion)"; then continue; fi
    hold="${hold:-2}"
    hash="$(job_hash scripts/demo/highlight.tape.tmpl "$style $motion $hold")"
    if unchanged "style-$style" "$hash" "$(style_img "$style" "$motion")"; then echo "== highlight $style ($motion): unchanged, skipped"; continue; fi
    pos=$((pos + 1))
    w=8; [[ "$motion" == animated ]] && w=15
    printf '%s %s %s style %s %s\n' "$w" "$pos" "$hash" "$style" "$motion $hold" >>"$queue"
  done <<<"$highlight_list"
fi
q_hash=(); q_kind=(); q_name=(); q_arg=()
while read -r _ _ hash kind name arg; do
  q_hash+=("$hash"); q_kind+=("$kind"); q_name+=("$name"); q_arg+=("$arg")
done < <(sort -k1,1nr -k2,2n "$queue")

# The pool: slots hold the pid, log and name of the job in them. bash 3.2 has no
# `wait -n`, so poll `jobs -rp`. A job's report is printed when it finishes.
# After a failure no new job starts; the running ones finish, then the run fails.
slot_pid=(); slot_log=(); slot_name=(); slot_id=(); slot_hash=()
for ((s = 0; s < jobs_max; s++)); do slot_pid+=(""); slot_log+=(""); slot_name+=(""); slot_id+=(""); slot_hash+=(""); done
next=0
failed_names=""
while :; do
  running=" $(jobs -rp | tr '\n' ' ')"
  busy=0
  for ((s = 0; s < jobs_max; s++)); do
    pid="${slot_pid[$s]}"
    if [[ -n "$pid" ]]; then
      if [[ "$running" == *" $pid "* ]]; then busy=$((busy + 1)); continue; fi
      if wait "$pid"; then
        echo "${slot_hash[$s]}" >"$stamps/${slot_id[$s]}"
      else
        failed_names="$failed_names ${slot_name[$s]}"
      fi
      cat "${slot_log[$s]}"
      slot_pid[s]=""
    fi
    if [[ -z "$failed_names" && "$next" -lt "${#q_kind[@]}" ]]; then
      name="${q_name[$next]}"
      log="$scratch/$next-$name.log"
      if [[ "${q_kind[$next]}" == tape ]]; then
        run_tape "${q_arg[$next]}" >"$log" 2>&1 </dev/null &
      else
        run_style "$name" "${q_arg[$next]}" >"$log" 2>&1 </dev/null &
      fi
      slot_pid[s]="$!"; slot_log[s]="$log"; slot_name[s]="$name"
      slot_id[s]="${q_kind[$next]}-$name"; slot_hash[s]="${q_hash[$next]}"
      next=$((next + 1))
      busy=$((busy + 1))
    fi
  done
  [[ "$busy" -gt 0 ]] || break
  sleep 0.2
done
if [[ -n "$failed_names" ]]; then
  echo "failed:$failed_names" >&2
  exit 1
fi
