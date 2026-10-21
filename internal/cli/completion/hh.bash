# bash completion for hh. Enable it with this line in ~/.bashrc:
#   eval "$(hh completion bash)"
# Subcommands and flags are listed here; Source and Host names come from
# `hh __complete`, which reads only the Cache.
_hh_complete() {
	local cur=${COMP_WORDS[COMP_CWORD]} prev=""
	local cfg="" sub="" skip=0 i w flags="" cands=""
	local subcommands=$'sync\nsearch\nsources\nconnect\nclear-cache\ncompletion'
	COMPREPLY=()
	((COMP_CWORD > 0)) && prev=${COMP_WORDS[COMP_CWORD - 1]}

	if [[ $prev == --config ]]; then
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -f -- "$cur"))
		return
	fi
	[[ $prev == --addr ]] && return

	for ((i = 1; i < COMP_CWORD; i++)); do
		w=${COMP_WORDS[i]}
		if ((skip)); then
			skip=0
			continue
		fi
		case $w in
		--config)
			cfg=${COMP_WORDS[i + 1]}
			skip=1
			;;
		--addr) skip=1 ;;
		--) return ;; # everything after -- goes to ssh
		-*) ;;
		*) [[ -z $sub ]] && sub=$w ;;
		esac
	done

	if [[ $cur == -* ]]; then
		case $sub in
		"") flags="--config --version --help" ;;
		sync) flags="--background --config" ;;
		search) flags="--json --config" ;;
		sources) flags="--json --config" ;;
		clear-cache | completion) flags="--config" ;;
		*) flags="--addr --dry-run --config" ;; # connect, or a bare Query
		esac
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "$flags" -- "$cur"))
		return
	fi

	case $sub in
	clear-cache | sources) return ;;
	completion)
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "zsh bash" -- "$cur"))
		return
		;;
	esac

	[[ -z $sub ]] && cands=$subcommands
	cfg=${cfg/#\~/$HOME}
	if [[ -n $cfg ]]; then
		cands+=$'\n'$("${COMP_WORDS[0]}" --config "$cfg" __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
	else
		cands+=$'\n'$("${COMP_WORDS[0]}" __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
	fi
	local IFS=$'\n'
	# shellcheck disable=SC2207
	COMPREPLY=($(compgen -W "$cands" -- "$cur"))
}
complete -F _hh_complete hh
