# bash completion for hh. Enable it with this line in ~/.bashrc:
#   eval "$(hh completion bash)"
# Subcommands and flags are listed here; Source and Host names come from
# `hh __complete`, which reads only the Cache.
_hh_complete() {
	local cur=${COMP_WORDS[COMP_CWORD]} prev=""
	local cfg="" cfgargs=() sub="" skip=0 i w flags="" cands=""
	local subcommands=$'sync\nsearch\nsources\nconnect\nclear-cache\ncompletion'
	# Setting flags; the ones in valueflags take a value in the next word.
	local settingflags="--auto-sync --no-auto-sync --stale-after --retry-after --warn-stale --no-warn-stale --address-preference --probe-ssh-config --no-probe-ssh-config --picker-layout --tile-flow --picker-highlight --picker-autocomplete --no-picker-autocomplete --picker-empty-choices"
	local valueflags=" --stale-after --retry-after --address-preference --picker-layout --tile-flow --picker-highlight --picker-empty-choices "
	COMPREPLY=()
	((COMP_CWORD > 0)) && prev=${COMP_WORDS[COMP_CWORD - 1]}

	if [[ $prev == --config ]]; then
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -f -- "$cur"))
		return
	fi
	[[ $prev == --addr || $valueflags == *" $prev "* ]] && return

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
		-*) [[ $valueflags == *" $w "* ]] && skip=1 ;;
		*) [[ -z $sub ]] && sub=$w ;;
		esac
	done

	if [[ $cur == -* ]]; then
		case $sub in
		"") flags="--config --version --help" ;;
		sync) flags="--config" ;;
		search) flags="--json --config" ;;
		sources) flags="--json --config" ;;
		clear-cache | completion) flags="--config" ;;
		*) flags="--addr --dry-run --config" ;; # connect, or a bare Query
		esac
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "$flags $settingflags" -- "$cur"))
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
	[[ -n $cfg ]] && cfgargs=(--config "$cfg")
	cands+=$'\n'$("${COMP_WORDS[0]}" ${cfgargs[@]+"${cfgargs[@]}"} __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
	local IFS=$'\n'
	# shellcheck disable=SC2207
	COMPREPLY=($(compgen -W "$cands" -- "$cur"))
}
complete -F _hh_complete hh
