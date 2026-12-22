# hh shell-init bash: eval "$(hh shell-init bash [--key KEY])"
#
# hhq [terms...] opens the Picker and puts the Search command up for editing
# (bash 4 or later), then runs it on Enter. Esc in the Picker does nothing.
# bash 3.2, which macOS ships, has no read -i: hhq prints the line instead.
hhq() {
  local line
  line=$(command hh __pick "$@") || return
  if ((BASH_VERSINFO[0] >= 4)); then
    read -r -e -i "$line" -p 'hhq> ' line || return
    [[ -n $line ]] || return 0
    history -s -- "$line"
    eval "$line"
  else
    printf '%s\n' "$line"
  fi
}

# The Shell widget: the Picker opens on the Terms of the `hh search` line being
# typed, and the Search command it prints replaces that line. Esc leaves the
# line as it was. Nothing binds it unless hh shell-init got --key.
_hh_pick_widget() {
  local line
  line=$(command hh __pick --prompt "$READLINE_LINE") || return 0
  READLINE_LINE=$line
  READLINE_POINT=${#line}
}
