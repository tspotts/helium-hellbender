# zsh completion for hh. Enable it with this line in ~/.zshrc:
#   eval "$(hh completion zsh)"
# Only subcommands and flags are offered, all listed here.
_hh() {
	local cur=$words[CURRENT] prev=$words[CURRENT-1]
	local sub="" skip=0 i w
	local -a flags
	local -a subcommands=(sync search sources connect clear-cache completion)

	if [[ $prev == --config ]]; then
		_files
		return
	fi
	[[ $prev == --addr ]] && return

	for ((i = 2; i < CURRENT; i++)); do
		w=$words[i]
		if ((skip)); then
			skip=0
			continue
		fi
		case $w in
		--config | --addr) skip=1 ;;
		--) return ;; # everything after -- goes to ssh
		-*) ;;
		*) [[ -z $sub ]] && sub=$w ;;
		esac
	done

	if [[ $cur == -* ]]; then
		case $sub in
		"") flags=(--config --version --help) ;;
		sync) flags=(--config) ;;
		search) flags=(--json --config) ;;
		sources) flags=(--json --config) ;;
		clear-cache | completion) flags=(--config) ;;
		*) flags=(--addr --dry-run --config) ;; # connect, or a bare Query
		esac
		compadd -a flags
		return
	fi

	case $sub in
	clear-cache | sources) return ;;
	completion)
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
