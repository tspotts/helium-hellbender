# hh shell integration for zsh. Enable it with this line in ~/.zshrc:
#   eval "$(hh init zsh)"
# It wraps hh so that F3 in the Picker returns to the prompt with
# "hh search <query>" typed in, ready to edit or run. Everything else about hh
# is unchanged.
hh() {
	local f rc
	f=$(mktemp "${TMPDIR:-/tmp}/hh-prompt.XXXXXX") || {
		command hh "$@"
		return
	}
	{
		HH_PROMPT_FILE=$f command hh "$@"
		rc=$?
		[[ -s $f ]] && print -rz -- "$(<$f)"
	} always {
		rm -f -- "$f" # also when ctrl-c cuts the function short
	}
	return $rc
}
