package cli

import (
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/tspotts/helium-hellbender/internal/runner"
)

// colour is the escape sequence that starts a colour. These are the codes sshp
// uses (0;3Nm, then 0m), which every terminal that has colour understands, so
// the output needs no downsampling.
type colour string

const (
	cyan    colour = "\x1b[0;36m" // a Host's label or name
	green   colour = "\x1b[0;32m" // what a Host printed on stdout; success
	red     colour = "\x1b[0;31m" // what a Host printed on stderr; failure
	magenta colour = "\x1b[0;35m" // counts, and the notes about a Host's output
	dim     colour = "\x1b[2m"    // hh's own notes in the Joined output, told from what a Host printed

	yellowBold colour = "\x1b[1;33m" // a heading of a help page
	blue       colour = "\x1b[0;34m" // a flag, a command or a value inside a sentence of a help page

	sgrReset = "\x1b[0m"
)

// ink paints the text hh exec prints to one stream. The zero value paints
// nothing, so a writer that is not a colour terminal needs no special case.
type ink struct{ on bool }

// newInk is the ink for w: colour when w is a colour terminal, or when
// CLICOLOR_FORCE asks for it (to keep colour through a pipe, as in `| less -R`),
// and never when NO_COLOR is set to something (an empty value is ignored). Each stream has its own, so with stdout piped
// and stderr on a terminal only what goes to stderr is coloured. Call it before
// w is wrapped (guardOutput): colorprofile looks at the file itself.
func newInk(w io.Writer) ink { return ink{on: wantsColour(w, os.Environ())} }

// wantsColour is the rule of newInk for an environment. NO_COLOR is read here
// and not left to colorprofile: no-color.org says any value that is not empty
// turns colour off, and a forced colour must not beat it.
func wantsColour(w io.Writer, env []string) bool {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "NO_COLOR="); ok && v != "" {
			return false
		}
	}
	return colorprofile.Detect(w, env) >= colorprofile.ANSI
}

// paint is text in colour c, ended with a reset so nothing after it is
// coloured. Empty text is returned as it is: an empty line has no codes in it.
func (k ink) paint(c colour, text string) string {
	if !k.on || text == "" {
		return text
	}
	return string(c) + text + sgrReset
}

// stream paints what a Host printed on s: stdout green, stderr red.
func (k ink) stream(s runner.Stream, text string) string {
	if s == runner.Stderr {
		return k.paint(red, text)
	}
	return k.paint(green, text)
}

// result paints a Result's words: green for a success, red for anything else.
func (k ink) result(r runner.Result, text string) string {
	if r.Kind == runner.Succeeded {
		return k.paint(green, text)
	}
	return k.paint(red, text)
}
