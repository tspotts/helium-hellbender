# bash completion for hh. Enable it with this line in ~/.bashrc:
#   eval "$(hh completion bash)"
# Only subcommands and flags are offered, all listed here.
_hh_complete() {
	local cur=${COMP_WORDS[COMP_CWORD]} prev=""
	local sub="" skip=0 i w flags=""
	local subcommands=$'sync\nsearch\nexec\nsources\nsample\nconfig\nconnect\nclear-cache\ncompletion\ninit\nexample-config\nversion'
	# Setting flags; the ones in valueflags take a value in the next word.
	local settingflags="--auto-sync --no-auto-sync --stale-after --retry-after --warn-stale --no-warn-stale --address-preference --probe-ssh-config --no-probe-ssh-config --picker-layout --tile-flow --picker-highlight --picker-autocomplete --no-picker-autocomplete --picker-empty-choices --picker-selection"
	local valueflags=" --count --host --scope --option -o --max-jobs -m --timeout --retries --retry-delay --stale-after --retry-after --address-preference --picker-layout --tile-flow --picker-highlight --picker-empty-choices --picker-selection "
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
		--config | --addr) skip=1 ;;
		--) return ;; # everything after -- goes to ssh (connect) or is the Remote command (exec)
		-*) [[ $valueflags == *" $w "* ]] && skip=1 ;;
		*) [[ -z $sub ]] && sub=$w ;;
		esac
	done

	if [[ $cur == -* ]]; then
		case $sub in
		"") flags="--config --version --help" ;;
		sync) flags="--config" ;;
		search) flags="--long --json --config" ;;
		exec) flags="--addr --anonymous --diff --dry-run --fail-fast --group --join --max-jobs --one-per-line --option --probe --quiet --retries --retry-delay --timeout --trim --config" ;;
		sources) flags="--json --config" ;;
		sample) flags="--count --host --scope --config" ;;
		clear-cache | completion | init | config | example-config | version) flags="--config" ;;
		*) flags="--addr --dry-run --config" ;; # connect, or a bare Query
		esac
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "$flags $settingflags" -- "$cur"))
		return
	fi

	case $sub in
	clear-cache | sources) return ;;
	config)
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "check" -- "$cur"))
		return
		;;
	example-config)
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "inventory gcp chef relbase" -- "$cur"))
		return
		;;
	completion | init)
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "zsh bash" -- "$cur"))
		return
		;;
	esac

	if [[ -z $sub ]]; then
		local IFS=$'\n'
		# shellcheck disable=SC2207
		COMPREPLY=($(compgen -W "$subcommands" -- "$cur"))
	fi
}
complete -F _hh_complete hh
