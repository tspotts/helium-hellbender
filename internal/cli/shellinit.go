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

// handOff is what F3 and F4 in the Picker do: they give the shell one command
// line (`hh search <query>`, or `hh exec <query> -- ` with a space after the
// --, where the Caret should land). With the shell integration active
// (promptFileEnv is set) the line goes to that file for the wrapper to put on
// the prompt; without it the line is printed, so it can be copied.
func (a *app) handOff(line string) int {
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

// execCommandLine is `hh exec` followed by the terms of query, each quoted for
// a POSIX shell where it needs it, then " -- " with a trailing space: the
// Remote command is what the user types next.
//
// A Term that starts with "-" cannot be handed over. F3's guard (a -- before
// the Terms) does not carry over, since here -- starts the Remote command, and
// hh exec reads "--" as that start, "--dry-run" or "-m" as a flag and any other
// such word as a usage error. A line with it would mean something else than the
// Query the Picker showed ("a -- b" would run b on the Host a), so it is an
// error that names the Term, and nothing is handed over.
//
// The same goes for a first Term that reads as user@Query: hh exec takes the
// user and searches the rest, where the Picker searched "alice@x.internal"
// as typed, so the Hosts would not be the ones it showed.
func execCommandLine(query string) (string, error) {
	parts := []string{"hh", "exec"}
	for i, t := range strings.Fields(query) {
		if isFlag(t) {
			return "", fmt.Errorf("F4: hh exec cannot take the Term %q, which starts with \"-\"; use F3 (hh search) or change the Query", t)
		}
		if i == 0 && userAtQuery.MatchString(t) {
			return "", fmt.Errorf("F4: hh exec would read the first Term %q as user@Query and search for something else than the Picker did; use F3 (hh search) or change the Query", t)
		}
		parts = append(parts, shellQuote(t))
	}
	return strings.Join(parts, " ") + " -- ", nil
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
