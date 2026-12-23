# hh shell integration for bash. Enable it with this line in ~/.bashrc:
#   eval "$(hh init bash)"
# It wraps hh so that F3 in the Picker returns to the prompt with
# "hh search <query>" typed in, ready to edit or run. Everything else about hh
# is unchanged.
#
# Bash has no way to fill the next prompt from a function, so this binds a
# readline macro to the terminal's "all OK" reply (ESC [ 0 n) and asks the
# terminal for that reply (ESC [ 5 n). A terminal that does not answer the
# status report leaves the prompt empty.
hh() {
	local f rc line
	f=$(mktemp "${TMPDIR:-/tmp}/hh-prompt.XXXXXX") || {
		command hh "$@"
		return
	}
	# Ctrl-C would abort the function before RETURN runs, so catch it: the
	# function then ends normally and the RETURN trap removes the file.
	local oldint
	oldint=$(trap -p INT)
	# shellcheck disable=SC2064 # $f is meant to be expanded now
	trap "rm -f -- '$f'; trap - RETURN INT; ${oldint:-:}" RETURN
	trap : INT
	HH_PROMPT_FILE=$f command hh "$@"
	rc=$?
	if [[ -s $f ]]; then
		line=$(<"$f")
		line=${line//\\/\\\\}
		line=${line//\"/\\\"}
		bind "\"\\e[0n\": \"$line\""
		printf '\e[5n'
	fi
	return $rc
}
