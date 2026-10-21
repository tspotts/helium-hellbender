# zsh completion for hh. Enable it with this line in ~/.zshrc:
#   eval "$(hh completion zsh)"
# Subcommands and flags are listed here; Source and Host names come from
# `hh __complete`, which reads only the Cache.
_hh() {
	local cur=$words[CURRENT] prev=$words[CURRENT-1]
	local cfg="" sub="" skip=0 i w
	local -a flags cands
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
		--config)
			cfg=$words[i+1]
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
		"") flags=(--config --version --help) ;;
		sync) flags=(--background --config) ;;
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

	[[ -z $sub ]] && cands=($subcommands)
	cfg=${cfg/#\~/$HOME}
	if [[ -n $cfg ]]; then
		cands+=(${(f)"$($words[1] --config $cfg __complete "${(@)words[2,CURRENT]}" 2>/dev/null)"})
	else
		cands+=(${(f)"$($words[1] __complete "${(@)words[2,CURRENT]}" 2>/dev/null)"})
	fi
	compadd -a cands
}

(($+functions[compdef])) || {
	autoload -Uz compinit
	compinit
}
compdef _hh hh
