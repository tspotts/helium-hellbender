# zsh completion for hh. Enable it with this line in ~/.zshrc:
#   eval "$(hh completion zsh)"
# Only subcommands and flags are offered, all listed here.
_hh() {
	local cur=$words[CURRENT] prev=$words[CURRENT-1]
	local sub="" skip=0 i w
	local -a flags
	local -a subcommands=(sync search exec sources sample config connect clear-cache completion init example-config version)
	# Setting flags; the ones in valueflags take a value in the next word.
	local -a settingflags=(--auto-sync --no-auto-sync --stale-after --retry-after --warn-stale --no-warn-stale --address-preference --probe-ssh-config --no-probe-ssh-config --picker-layout --tile-flow --picker-highlight --picker-autocomplete --no-picker-autocomplete --picker-empty-choices --picker-selection)
	local -a valueflags=(--count --host --scope --option -o --max-jobs -m --timeout --retries --retry-delay --stale-after --retry-after --address-preference --picker-layout --tile-flow --picker-highlight --picker-empty-choices --picker-selection)

	if [[ $prev == --config ]]; then
		_files
		return
	fi
	[[ $prev == --addr ]] && return
	((${valueflags[(Ie)$prev]})) && return

	for ((i = 2; i < CURRENT; i++)); do
		w=$words[i]
		if ((skip)); then
			skip=0
			continue
		fi
		case $w in
		--config | --addr) skip=1 ;;
		--) return ;; # everything after -- goes to ssh (connect) or is the Remote command (exec)
		-*) ((${valueflags[(Ie)$w]})) && skip=1 ;;
		*) [[ -z $sub ]] && sub=$w ;;
		esac
	done

	if [[ $cur == -* ]]; then
		case $sub in
		"") flags=(--config --version --help) ;;
		sync) flags=(--config) ;;
		search) flags=(--long --json --config) ;;
		exec) flags=(--addr --anonymous --diff --dry-run --fail-fast --group --join --max-jobs --one-per-line --option --probe --quiet --retries --retry-delay --timeout --trim --config) ;;
		sources) flags=(--json --config) ;;
		sample) flags=(--count --host --scope --config) ;;
		clear-cache | completion | init | config | example-config | version) flags=(--config) ;;
		*) flags=(--addr --dry-run --config) ;; # connect, or a bare Query
		esac
		compadd -a flags settingflags
		return
	fi

	case $sub in
	clear-cache | sources) return ;;
	config)
		compadd check
		return
		;;
	example-config)
		compadd inventory gcp chef relbase
		return
		;;
	completion | init)
		compadd zsh bash
		return
		;;
	esac

	if [[ -z $sub ]]; then
		compadd -a subcommands
	fi
}

(($+functions[compdef])) || {
	autoload -Uz compinit
	compinit
}
compdef _hh hh
