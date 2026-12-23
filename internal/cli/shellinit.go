package cli

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// promptFileEnv names the file the shell integration reads after hh returns. A
// child process cannot type into its parent shell's prompt, so the wrapper that
// `hh init` prints sets this variable and puts the file's contents on the
// prompt itself.
const promptFileEnv = "HH_PROMPT_FILE"

var (
	//go:embed shellinit/hh.zsh
	zshInit string
	//go:embed shellinit/hh.bash
	bashInit string
)

// cmdInit runs `hh init <zsh|bash>`: print the shell integration to stdout.
func (a *app) cmdInit(args []string) int {
	if len(args) != 1 {
		return a.usage("init: want one shell, zsh or bash")
	}
	switch args[0] {
	case "zsh":
		fmt.Fprint(a.out, zshInit)
	case "bash":
		fmt.Fprint(a.out, bashInit)
	default:
		return a.usage(fmt.Sprintf("init: unknown shell %q (want zsh or bash)", args[0]))
	}
	return ExitOK
}

// handOffSearch is what F3 in the Picker does: it gives the shell the command
// `hh search <query>`. With the shell integration active (promptFileEnv is set)
// the line goes to that file for the wrapper to put on the prompt; without it
// the line is printed, so it can be copied.
func (a *app) handOffSearch(query string) int {
	line := searchCommandLine(query)
	if path := os.Getenv(promptFileEnv); path != "" {
		if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
			return a.fail(fmt.Errorf("write %s: %w", promptFileEnv, err))
		}
		return ExitOK
	}
	fmt.Fprintln(a.out, line)
	shell := "zsh"
	if filepath.Base(os.Getenv("SHELL")) == "bash" {
		shell = "bash"
	}
	fmt.Fprintf(a.err, "hh: to have this line land on your prompt, add eval \"$(hh init %s)\" to your shell rc file\n", shell)
	return ExitOK
}

// searchCommandLine is `hh search` followed by the terms of query, each quoted
// for a POSIX shell where it needs it ("!", "*" and "$" all do).
func searchCommandLine(query string) string {
	parts := []string{"hh", "search"}
	terms := strings.Fields(query)
	if slices.ContainsFunc(terms, isFlag) {
		parts = append(parts, "--") // so `hh search` reads a term like -x as a term
	}
	for _, t := range terms {
		parts = append(parts, shellQuote(t))
	}
	return strings.Join(parts, " ")
}

// shellSafe is what needs no quoting. "=" is safe except first, where zsh reads
// =foo as the path of the command foo.
var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+:,./-][A-Za-z0-9_@%+=:,./-]*$`)

// shellQuote returns s as one shell word.
func shellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
