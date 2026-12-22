package cli

import (
	_ "embed"
	"fmt"
	"strings"
)

// The shell code is in files so a shell can be pointed at it; the e2e tests
// run it in real zsh and bash.
var (
	//go:embed shellinit/hh.zsh
	zshInit string
	//go:embed shellinit/hh.bash
	bashInit string
)

// cmdShellInit runs `hh shell-init <zsh|bash> [--key KEY]`: print shell code
// for `eval`. It defines hhq, which runs the Picker and leaves the Search
// command on the next prompt, and, only when --key is given, binds KEY to the
// Shell widget, which does the same over the line being typed.
func (a *app) cmdShellInit(args []string) int {
	var shell, key string
	haveKey := false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--key":
			if i+1 >= len(args) {
				return a.usage("shell-init: --key needs a value")
			}
			key, haveKey = args[i+1], true
			i++
		case isFlag(args[i]):
			return a.usage(fmt.Sprintf("shell-init: unknown flag %q", args[i]))
		case shell == "":
			shell = args[i]
		default:
			return a.usage("shell-init: want one shell, zsh or bash")
		}
	}
	if shell == "" {
		return a.usage("shell-init: want one shell, zsh or bash")
	}
	if haveKey && (key == "" || strings.ContainsAny(key, "'\"\n")) {
		return a.usage("shell-init: --key must be a key sequence such as ^X^H, with no quotes")
	}

	switch shell {
	case "zsh":
		fmt.Fprint(a.out, zshInit)
		if haveKey {
			fmt.Fprintf(a.out, "bindkey '%s' _hh_pick_widget\n", key)
		}
	case "bash":
		fmt.Fprint(a.out, bashInit)
		if haveKey {
			// READLINE_LINE, which the widget sets, arrived in bash 4.
			fmt.Fprintf(a.out, "((BASH_VERSINFO[0] >= 4)) && bind -x '\"%s\": _hh_pick_widget'\n", readlineKey(key))
		}
	default:
		return a.usage(fmt.Sprintf("shell-init: unknown shell %q (want zsh or bash)", shell))
	}
	return ExitOK
}

// readlineKey is key in readline notation: each ^X (caret and a letter), as
// zsh's bindkey writes a control key, becomes \C-x.
func readlineKey(key string) string {
	var b strings.Builder
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c == '^' && i+1 < len(key) && (key[i+1]|0x20 >= 'a' && key[i+1]|0x20 <= 'z') {
			b.WriteString(`\C-` + strings.ToLower(key[i+1:i+2]))
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
