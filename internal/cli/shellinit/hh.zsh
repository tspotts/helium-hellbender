# hh shell integration for zsh. Enable it with this line in ~/.zshrc:
#   eval "$(hh init zsh)"
# It wraps hh so that F3 and F4 in the Picker return to the prompt with
# "hh search <query>" or "hh exec <query> -- " typed in, ready to edit or run
# (F4 leaves the Caret after the space, for the Remote command). Everything else
# about hh is unchanged.
hh() {
	local f rc
	f=$(mktemp "${TMPDIR:-/tmp}/hh-prompt.XXXXXX") || {
		command hh "$@"
		return
	}
	{
		HH_PROMPT_FILE=$f command hh "$@"
		rc=$?
		# $(<file) strips only newlines, so F4's space after -- stays.
		[[ -s $f ]] && print -rz -- "$(<$f)"
	} always {
		rm -f -- "$f" # also when ctrl-c cuts the function short
	}
	return $rc
}
