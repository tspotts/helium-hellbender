package cli

import (
	_ "embed"
	"fmt"
)

// The scripts list subcommands and flags themselves (ADR 0001): adding a
// subcommand or flag to the help pages (help.go) means adding it to both files.
var (
	//go:embed completion/hh.zsh
	zshCompletion string
	//go:embed completion/hh.bash
	bashCompletion string
)

// cmdCompletion runs `hh completion <zsh|bash>`: print the script to stdout.
func (a *app) cmdCompletion(args []string) int {
	if len(args) != 1 {
		return a.usage("completion: want one shell, zsh or bash")
	}
	switch args[0] {
	case "zsh":
		fmt.Fprint(a.out, zshCompletion)
	case "bash":
		fmt.Fprint(a.out, bashCompletion)
	default:
		return a.usage(fmt.Sprintf("completion: unknown shell %q (want zsh or bash)", args[0]))
	}
	return ExitOK
}
