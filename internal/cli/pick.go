package cli

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/picker"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// cmdPick runs `hh __pick [--prompt LINE] [terms...]`, the half of the shell
// functions that `hh shell-init` prints which talks to hh. It always opens the
// Picker (even over one match or none, where plain `hh` would connect or give
// up) and prints the line the shell should put on the prompt, never
// connecting: the shell captures stdout, which ssh needs.
//
// --prompt is the line being edited. When it begins `hh search`, its Terms
// seed the Picker and what follows them (flags, a pipe) is kept; any other
// line seeds nothing and is replaced.
func (a *app) cmdPick(args []string) int {
	var terms []string
	var rest string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--prompt":
			if i+1 >= len(args) {
				return a.usage("__pick: --prompt needs a value")
			}
			if seed, tail, ok := splitPrompt(args[i+1]); ok {
				terms, rest = seed, tail
			}
			i++
		case isFlag(args[i]):
			return a.usage(fmt.Sprintf("__pick: unknown flag %q", args[i]))
		default:
			terms = append(terms, args[i])
		}
	}
	if !isTTY() {
		return a.fail(fmt.Errorf("the Picker needs a terminal"))
	}

	if a.cache == nil {
		c, err := cache.Open(cachePath())
		if err != nil {
			return a.fail(err)
		}
		defer c.Close()
		if err := syncer.PruneRemoved(a.cfg, c); err != nil {
			return a.fail(err)
		}
		a.cache = c
	}
	loaded, _, code := a.loadAndSearch(terms, false)
	if code != ExitOK {
		return code
	}
	act, err := runPicker(a.newPicker(loaded, strings.Join(terms, " ")))
	switch {
	case err != nil:
		return a.fail(err)
	case act.Kind == picker.ActionSearchCommand:
		fmt.Fprintln(a.out, searchCommand(act.Query)+rest)
	case act.Kind == picker.ActionChoose:
		fmt.Fprintln(a.out, "hh "+shellQuote(act.Host.Name))
	default:
		return ExitError
	}
	return ExitOK
}

// splitPrompt reads a shell prompt line that begins `hh search`: its Terms,
// and the rest of the line to keep after them. The rest holds the flags
// (--long, --json) and everything from the first unquoted shell operator on,
// each led by a space. ok is false for any other line.
func splitPrompt(line string) (terms []string, rest string, ok bool) {
	words, tail := shellWords(line)
	if len(words) < 2 || words[0] != "hh" || words[1] != "search" {
		return nil, "", false
	}
	for _, w := range words[2:] {
		if isFlag(w) {
			rest += " " + w
		} else {
			terms = append(terms, w)
		}
	}
	if tail != "" {
		rest += " " + tail
	}
	return terms, rest, true
}

// shellWords splits line the way a POSIX shell reads words (single quotes,
// double quotes and backslashes) and stops at the first unquoted operator
// (| & ; < > or a parenthesis); tail is the text from there on.
func shellWords(line string) (words []string, tail string) {
	var cur strings.Builder
	inWord := false
	flush := func() {
		if inWord {
			words = append(words, cur.String())
			cur.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(line); {
		r, n := utf8.DecodeRuneInString(line[i:])
		switch {
		case r == '\'':
			inWord = true
			end := strings.IndexByte(line[i+1:], '\'')
			if end < 0 {
				cur.WriteString(line[i+1:])
				i = len(line)
				continue
			}
			cur.WriteString(line[i+1 : i+1+end])
			i += end + 2
			continue
		case r == '"':
			inWord = true
			i++
			for i < len(line) && line[i] != '"' {
				if line[i] == '\\' && i+1 < len(line) && strings.IndexByte("\"\\$`", line[i+1]) >= 0 {
					i++
				}
				cur.WriteByte(line[i])
				i++
			}
			i++
			continue
		case r == '\\' && i+1 < len(line):
			inWord = true
			i++
			r, n = utf8.DecodeRuneInString(line[i:])
			cur.WriteRune(r)
		case strings.ContainsRune(" \t\n", r):
			flush()
		case strings.ContainsRune("|&;<>()", r):
			flush()
			return words, strings.TrimSpace(line[i:])
		default:
			inWord = true
			cur.WriteRune(r)
		}
		i += n
	}
	flush()
	return words, ""
}
