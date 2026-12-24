package e2e

import (
	"regexp"
	"strings"
	"testing"
)

// The help pages are coloured as sshp's help is, in a two-tone scheme: the art
// of the banner is magenta and the lines beside it dim, a heading is bold
// yellow, what you pick from a list (a flag, a command, an environment
// variable, an exit code) is green, and what you run or open (the usage line,
// an example's command, the Documentation URL) is cyan. Inside a sentence a
// flag, a command, a quoted value or a path is blue.
//
// Colour follows the terminal and NO_COLOR as in hh exec, so it has no flag, and
// a page on a pipe is the plain text. The e2e output is never a terminal, so the
// colour tests force it with CLICOLOR_FORCE=1. Cyan, green, magenta, dim and
// paint are in exec_colour_test.go.

const (
	boldYellow = "\x1b[1;33m"
	blue       = "\x1b[0;34m" // a flag, a command or a value inside a sentence
)

var sgrRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// helpPages are the two pages and how to ask for each.
var helpPages = map[string][]string{
	"hh --help":      {"--help"},
	"hh exec --help": {"exec", "--help"},
}

// A coloured page is the plain page with codes added: take them out and the
// text is the same, byte for byte, so layout, wrapping and every other test of
// the help hold for both.
func TestColouredHelpIsThePlainHelpWithCodesAdded(t *testing.T) {
	t.Parallel()
	for name, args := range helpPages {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			plain := e.run(args...)
			e.extraEnv = forceColour
			coloured := e.run(args...)
			if plain.code != 0 || coloured.code != 0 {
				t.Fatalf("exit codes %d, %d", plain.code, coloured.code)
			}
			if !strings.Contains(coloured.stdout, "\x1b[") {
				t.Fatalf("no colour with CLICOLOR_FORCE=1:\n%s", coloured.stdout)
			}
			if got := sgrRE.ReplaceAllString(coloured.stdout, ""); got != plain.stdout {
				t.Errorf("without its codes the coloured page differs from the plain one:\n%s\nwant\n%s", got, plain.stdout)
			}
		})
	}
}

// Colour is never on a pipe, with NO_COLOR (any value that is not empty, and it
// beats a forced colour) or with CLICOLOR_FORCE=0.
func TestHelpIsPlainWhenColourIsNotAsked(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		env  []string
	}{
		{"not a terminal", nil},
		{"CLICOLOR_FORCE=0", []string{"CLICOLOR_FORCE=0"}},
		{"NO_COLOR with forced colour", []string{"CLICOLOR_FORCE=1", "NO_COLOR=1"}},
		{"NO_COLOR with any value", []string{"CLICOLOR_FORCE=1", "NO_COLOR=yes"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for name, args := range helpPages {
				e := newEnv(t)
				e.extraEnv = c.env
				if r := e.run(args...); r.code != 0 || strings.Contains(r.stdout+r.stderr, "\x1b") {
					t.Errorf("%s: got escape codes (exit %d)", name, r.code)
				}
			}
		})
	}
}

// Only the help pages are coloured: the version, which scripts and bug reports
// read, and the text of a usage error are plain even when colour is forced.
func TestOnlyTheHelpPagesAreColoured(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--version"}, {"version"}, {"--no-such-flag"}, {"exec"}} {
		e := newEnv(t)
		e.extraEnv = forceColour
		if r := e.run(args...); strings.Contains(r.stdout+r.stderr, "\x1b") {
			t.Errorf("hh %v: escape codes in\n%s%s", args, r.stdout, r.stderr)
		}
	}
}

// helpHas fails unless the coloured page has the line want, which is written as
// it should look with its codes.
func helpHas(t *testing.T, page, want string) {
	t.Helper()
	for _, l := range lines(page) {
		if l == want {
			return
		}
	}
	t.Errorf("no line %q in\n%s", want, page)
}

func colouredHelp(t *testing.T, args ...string) string {
	t.Helper()
	e := newEnv(t)
	e.extraEnv = forceColour
	r := e.run(args...)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	return r.stdout
}

// The banner: the art is magenta and each line of text beside it is dim, with
// the gap between them plain.
func TestHelpBannerArtIsMagentaAndTextIsDim(t *testing.T) {
	t.Parallel()
	for name, args := range helpPages {
		t.Run(name, func(t *testing.T) {
			page := colouredHelp(t, args...)
			helpHas(t, page, paint(magenta, " _     _"))
			helpHas(t, page, paint(magenta, "|_| |_|_| |_|")+"  "+paint(dim, "MIT License"))
			helpHas(t, page, paint(magenta, "| '_ \\| '_ \\")+"   "+paint(dim, "Source: https://github.com/tspotts/helium-hellbender"))
			if !strings.Contains(page, paint(magenta, "| |__ | |__")+"    "+dim+"helium-hellbender (v") {
				t.Errorf("the title row is not magenta art, a gap and dim text:\n%s", page)
			}
		})
	}
}

// A heading is bold yellow up to its colon; a note after it is plain.
func TestHelpHeadingsAreBoldYellow(t *testing.T) {
	t.Parallel()
	over := colouredHelp(t, "--help")
	helpHas(t, over, paint(boldYellow, "USAGE:"))
	helpHas(t, over, paint(boldYellow, "SETTING OPTIONS:")+" (each replaces its [settings] key for one run)")
	helpHas(t, over, paint(boldYellow, "EXIT CODES:"))
	helpHas(t, over, paint(boldYellow, "MORE:"))
	ex := colouredHelp(t, "exec", "--help")
	helpHas(t, ex, paint(boldYellow, "JOIN OPTIONS:")+" (with --join)")
	helpHas(t, ex, paint(boldYellow, "SSH OPTIONS:")+" (passed to ssh)")
	helpHas(t, ex, paint(boldYellow, "ENVIRONMENT:")+" (output is coloured on a terminal)")
}

// What you run is cyan: the usage lines, an example's command (not its
// sentence), and the lines under MORE that name a command or a URL.
func TestHelpWhatYouRunIsCyan(t *testing.T) {
	t.Parallel()
	over := colouredHelp(t, "--help")
	helpHas(t, over, paint(cyan, "    hh [options] [query] [--addr A] [--dry-run] [-- ssh-args...]"))
	helpHas(t, over, paint(cyan, "      hh web prod"))
	helpHas(t, over, "    Narrow the Hosts to a Query, and connect straight away if one matches.")
	helpHas(t, over, paint(cyan, "    Run hh exec --help for the options of hh exec."))
	helpHas(t, over, paint(cyan, "      https://github.com/tspotts/helium-hellbender/blob/main/docs/usage.md"))
	helpHas(t, over, "    Documentation:")
	ex := colouredHelp(t, "exec", "--help")
	helpHas(t, ex, paint(cyan, "    hh exec [options] <terms...> -- <remote command...>"))
	helpHas(t, ex, "    that user. The remote command is every word after the first "+paint(blue, "--")+", each one")
	helpHas(t, ex, paint(cyan, "      hh exec -j --diff -t web -- cat /etc/hosts"))
	helpHas(t, ex, "    The Setting options of "+paint(blue, "hh --help")+" work here too.")
}

// What you pick from a list is green: the entry, not its description. A short
// and a long flag are each green with the comma between them plain, an entry
// that is too long for the column is green on its own line, and the same goes
// for every heading that ends in OPTIONS, the commands and the environment. In
// the exit codes 0 is green and every other code, which is a failure, is red.
func TestHelpWhatYouPickIsGreen(t *testing.T) {
	t.Parallel()
	over := colouredHelp(t, "--help")
	helpHas(t, over, "  "+paint(green, "-h")+", "+paint(green, "--help")+"                 Print this message and exit.")
	helpHas(t, over, "  "+paint(green, "--config <file>")+"            Config file, defaults to "+paint(blue, "~/.config/hh/config.toml"))
	helpHas(t, over, "  "+paint(green, "--auto-sync")+"                    Start a background Sync when a Scope is due.")
	helpHas(t, over, "  "+paint(green, "--picker-empty-choices <how>")+"   Empty Choices: dim, hide or keep.")
	helpHas(t, over, "  "+paint(green, "sync [source...]")+"           Pull Sources into the Cache.")
	helpHas(t, over, "  "+paint(green, "[connect] [query]")+"          Connect to the matching Host; with several, pick")
	helpHas(t, over, "  "+paint(green, "search [--long | --json] [query]"))
	helpHas(t, over, "  "+paint(red, "130")+"  Interrupted.")
	helpHas(t, over, "  "+paint(green, "0")+"    Ok.")
	helpHas(t, over, "  "+paint(red, "3")+"    No match.")
	ex := colouredHelp(t, "exec", "--help")
	helpHas(t, ex, "  "+paint(green, "0")+"    Every Host succeeded.")
	helpHas(t, ex, "  "+paint(red, "6")+"    A Host did not succeed: it failed, was unreachable or timed out.")
	helpHas(t, ex, "  "+paint(green, "-1")+", "+paint(green, "--one-per-line")+"         List a group's Hosts one to a line, on a")
	helpHas(t, ex, "  "+paint(green, "-o")+", "+paint(green, "--option <key=val>")+"     An ssh option, as "+paint(blue, "-o key=val")+". May be repeated.")
	helpHas(t, ex, "  "+paint(green, "NO_COLOR")+"                   Any value that is not empty turns colour off.")
	helpHas(t, ex, "  "+paint(green, "CLICOLOR_FORCE=1")+"           Keep colour through a pipe, as in | "+paint(blue, "less -R")+".")
}

// Inside a sentence what you could type or find is blue: a flag, a command, a
// path, a variable, a quoted value. The rest of the sentence, and the entry it
// describes, keep their own colour.
func TestHelpWordsToTypeInASentenceAreBlue(t *testing.T) {
	t.Parallel()
	over := colouredHelp(t, "--help")
	helpHas(t, over, "                             Print the matching FQDNs, one to a line. "+paint(blue, "--long"))
	helpHas(t, over, "                             adds the address and Sources; "+paint(blue, "--json")+" is for")
	helpHas(t, over, "                             options, see "+paint(blue, `"hh exec --help"`)+".")
	helpHas(t, over, "  "+paint(green, "--config <file>")+"            Config file, defaults to "+paint(blue, "~/.config/hh/config.toml"))
	helpHas(t, over, "                             (or "+paint(blue, "$HH_CONFIG")+").")
	ex := colouredHelp(t, "exec", "--help")
	helpHas(t, ex, "    The terms are a Query, as in "+paint(blue, "hh search")+"; "+paint(blue, "user@")+" on the first one connects as")
	helpHas(t, ex, "    an argument to ssh. Options go before the "+paint(blue, "--")+".")
	helpHas(t, ex, "    Run "+paint(blue, "uname -r")+" on every Host matching web, and print each line a Host")
	helpHas(t, ex, "  "+paint(green, "-a")+", "+paint(green, "--anonymous")+"            Hide the "+paint(blue, `"[host] "`)+" prefix, defaults to false.")
	helpHas(t, ex, "                             Not with "+paint(blue, "--group")+" or "+paint(blue, "--join")+".")
	helpHas(t, ex, "  "+paint(green, "-o")+", "+paint(green, "--option <key=val>")+"     An ssh option, as "+paint(blue, "-o key=val")+". May be repeated.")
	helpHas(t, ex, "  "+paint(green, "CLICOLOR_FORCE=1")+"           Keep colour through a pipe, as in | "+paint(blue, "less -R")+".")
	helpHas(t, ex, "    The Setting options of "+paint(blue, "hh --help")+" work here too.")
}

// The marks that pick out those words are not part of the text: no page, plain
// or coloured, has a brace.
func TestHelpHasNoMarkupLeftInIt(t *testing.T) {
	t.Parallel()
	for name, args := range helpPages {
		for _, env := range [][]string{nil, forceColour} {
			e := newEnv(t)
			e.extraEnv = env
			if r := e.run(args...); strings.ContainsAny(r.stdout, "{}") {
				t.Errorf("%s (env %v): a brace in\n%s", name, env, r.stdout)
			}
		}
	}
}
