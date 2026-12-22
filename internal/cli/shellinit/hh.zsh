# hh shell-init zsh: eval "$(hh shell-init zsh [--key KEY])"
#
# hhq [terms...] opens the Picker and leaves the Search command on the next
# prompt, to run or edit. Esc leaves the prompt as it was.
hhq() {
  local line
  line=$(command hh __pick "$@") || return
  print -z -- "$line"
}

# The Shell widget: the Picker opens on the Terms of the `hh search` line being
# typed, and the Search command it prints replaces that line. Esc leaves the
# line as it was. Nothing binds it unless hh shell-init got --key.
_hh_pick_widget() {
  local line
  zle -I
  # zle gives a widget no terminal on stderr, and the Picker draws there.
  line=$(command hh __pick --prompt "$BUFFER" </dev/tty 2>/dev/tty) || { zle reset-prompt; return 0; }
  BUFFER=$line
  CURSOR=${#BUFFER}
  zle reset-prompt
}
zle -N _hh_pick_widget
