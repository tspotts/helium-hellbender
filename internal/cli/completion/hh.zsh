# zsh completion for hh. Enable it with this line in ~/.zshrc:
#   eval "$(hh completion zsh)"
# Subcommands and flags are listed here; Source and Host names come from
# `hh __complete`, which reads only the Cache.
_hh() {
	local cur=$words[CURRENT] prev=$words[CURRENT-1]
	local cfg="" sub="" skip=0 i w
	local -a flags cands cfgargs
	local -a subcommands=(sync search sources connect clear-cache completion)
	# Setting flags; the ones in valueflags take a value in the next word.
	local -a settingflags=(--auto-sync --no-auto-sync --stale-after --retry-after --warn-stale --no-warn-stale --address-preference --probe-ssh-config --no-probe-ssh-config --picker-layout --tile-flow --picker-highlight --picker-autocomplete --no-picker-autocomplete --picker-empty-choices)
	local -a valueflags=(--stale-after --retry-after --address-preference --picker-layout --tile-flow --picker-highlight --picker-empty-choices)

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
		--config)
			cfg=$words[i+1]
			skip=1
			;;
		--addr) skip=1 ;;
		--) return ;; # everything after -- goes to ssh
		-*) ((${valueflags[(Ie)$w]})) && skip=1 ;;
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
		compadd -a flags settingflags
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
	[[ -n $cfg ]] && cfgargs=(--config $cfg)
	cands+=(${(f)"$($words[1] $cfgargs __complete "${(@)words[2,CURRENT]}" 2>/dev/null)"})
	compadd -a cands
}

(($+functions[compdef])) || {
	autoload -Uz compinit
	compinit
}
compdef _hh hh
