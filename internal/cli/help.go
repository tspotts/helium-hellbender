package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
)

// The help pages are laid out as sshp's is: the banner, a line on what the tool
// is, then sections headed by capitals and a colon (USAGE, EXAMPLES, OPTIONS).
// An example is a sentence at four spaces and its command at six. A table of
// options or commands has its descriptions in one column, at 29 here (33 in the
// Setting options, whose flags are longer), and a description that wraps carries
// on in that column. A spec too long for the column leaves its description to
// the next line. Nothing is wider than 80 columns. e2e/help_test.go holds all
// of it, and that each example runs.
//
// Every flag named here must also be in the completion scripts (see
// completion.go); e2e's TestCompletionScriptsCoverUsageText holds both.

// cmdHelp prints the page for what the user asked for help with: the exec page
// for `hh exec --help`, and the overview for anything else. rest is the command
// line without the help flag and the --config flag.
func (a *app) cmdHelp(rest []string, info buildinfo.Info) int {
	page := overviewHelp
	if len(rest) > 0 && rest[0] == "exec" {
		page = execHelp
	}
	k := newInk(a.out)
	var b strings.Builder
	for _, r := range info.BannerRows() {
		b.WriteString(k.paint(magenta, r.Art) + r.Gap + k.paint(dim, r.Text) + "\n")
	}
	fmt.Fprint(a.out, b.String()+"\n"+paintHelp(k, page))
	return ExitOK
}

// The help is coloured in two tones, by its structure and not by what its words
// mean: a heading is bold yellow; what you pick from a list (a flag, a command,
// an environment variable, the 0 of the exit codes) is green, and any other exit
// code red; what you run or open (a usage
// line, an example's command, a line under MORE that names a command or a URL) is
// cyan; the words inside a sentence that you could type or find (a flag, a
// command, a path, a quoted value) are blue, marked with { } in the text; the
// banner's art is magenta and the text beside it dim (cmdHelp). A page
// with the zero ink comes out as it went in.

var helpHeadingRE = regexp.MustCompile(`^([A-Z][A-Z ]*[A-Z]:)(.*)$`)

// paintHelp is page with the colour of k added.
func paintHelp(k ink, page string) string {
	rows := strings.Split(page, "\n")
	section := ""
	for i, l := range rows {
		if m := helpHeadingRE.FindStringSubmatch(l); m != nil {
			section = strings.TrimSuffix(m[1], ":")
			rows[i] = k.paint(yellowBold, m[1]) + m[2]
			continue
		}
		trimmed := strings.TrimSpace(l)
		switch {
		case section == "USAGE" && strings.HasPrefix(l, "    hh "),
			section == "EXAMPLES" && strings.HasPrefix(l, "      "),
			section == "MORE" && (strings.HasPrefix(trimmed, "Run hh ") || strings.HasPrefix(trimmed, "https://")):
			rows[i] = k.paint(cyan, l)
		case isHelpTable(section) && len(l) > 2 && l[:2] == "  " && l[2] != ' ':
			rows[i] = paintTableRow(k, l, section)
		}
	}
	return helpSpanRE.ReplaceAllStringFunc(strings.Join(rows, "\n"), func(m string) string {
		return k.paint(blue, m[1:len(m)-1])
	})
}

// helpSpanRE is a span of a sentence that is coloured blue: the words you could
// type or find, written between { and } in the help text, which no page uses
// otherwise. The marks go whether or not there is colour.
var helpSpanRE = regexp.MustCompile(`\{[^{}\n]*\}`)

// isHelpTable is whether a section lists entries, each with a description in a
// column: the commands, every table of options, the environment, the exit codes.
func isHelpTable(section string) bool {
	return section == "COMMANDS" || section == "ENVIRONMENT" || section == "EXIT CODES" ||
		strings.HasSuffix(section, "OPTIONS")
}

// paintTableRow paints the entry at the start of a row of a table green, and
// leaves the gap and the description plain. An entry runs to the first two
// spaces, or to the end of a row that has no description (a spec too long for
// the column). Of "-h, --help" the short and the long flag are each green, and
// the comma between them is not, in a table of options. In the exit codes 0 is
// green and every other code is red, as a Result is in hh exec.
func paintTableRow(k ink, l, section string) string {
	end := strings.Index(l[2:], "  ")
	if end < 0 {
		end = len(l)
	} else {
		end += 2
	}
	entry, rest := l[2:end], l[end:]
	if section == "EXIT CODES" && entry != "0" {
		return "  " + k.paint(red, entry) + rest
	}
	if short, long, ok := strings.Cut(entry, ", "); ok && strings.HasSuffix(section, "OPTIONS") {
		return "  " + k.paint(green, short) + ", " + k.paint(green, long) + rest
	}
	return "  " + k.paint(green, entry) + rest
}

const overviewHelp = `Find Hosts across your Sources, then connect to one or run a command on many.

USAGE:
    hh [options] [query] [--addr A] [--dry-run] [-- ssh-args...]
    hh [options] <command> [args...]

COMMANDS:
  [connect] [query]          Connect to the matching Host; with several, pick
                             one in the Picker. The default command.
  search [--long | --json] [query]
                             Print the matching FQDNs, one to a line. {--long}
                             adds the address and Sources; {--json} is for
                             programs. Never connects.
  exec <terms...> -- <remote command...>
                             Run a command on every matching Host. For its
                             options, see {"hh exec --help"}.
  sync [source...]           Pull Sources into the Cache.
  sources [--json]           Show each Source and Scope: last sync, stale,
                             errors.
  sample <source> [--count N] [--host NAME] [--scope SCOPE]
                             Fetch a Source live and save a Sample of its
                             first Hosts (default 3).
  config check               Check every Template against the saved Samples;
                             exit 1 on any problem. Works offline.
  clear-cache                Delete the Cache; the next sync refills it.
  completion <zsh|bash>      Print a shell completion script.
  init <zsh|bash>            Print the shell integration: F3 and F4 in the
                             Picker put a command on your prompt.
  example-config [type]      Print the Example config, or one Source's entry
                             (inventory, gcp, chef, relbase).
  version                    Print the build facts.

EXAMPLES:
    Open the Picker over every Host, and connect to the one you choose.

      hh

    Narrow the Hosts to a Query, and connect straight away if one matches.

      hh web prod

    Print the names of the Hosts a Query matches, one to a line.

      hh search web prod

    Run uptime on every Host matching web, and print what each one says.

      hh exec web -- uptime

    Pull every Source into the Cache, then see how each one did.

      hh sync && hh sources

OPTIONS:
  -h, --help                 Print this message and exit.
  --config <file>            Config file, defaults to {~/.config/hh/config.toml}
                             (or {$HH_CONFIG}).
  --version                  Print the one-line version and exit.

SETTING OPTIONS: (each replaces its [settings] key for one run)
  --address-preference <list>    Order of internal, external, name.
  --auto-sync                    Start a background Sync when a Scope is due.
  --no-auto-sync                 Never start one.
  --picker-autocomplete          Tab completes the Filter term at the Caret.
  --no-picker-autocomplete       Tab does nothing.
  --picker-empty-choices <how>   Empty Choices: dim, hide or keep.
  --picker-highlight <name>      How the Picker draws the Highlight.
  --picker-layout <name>         Picker layout: stacked, side-by-side or auto.
  --picker-selection <name>      How the Host list draws the Selection.
  --probe-ssh-config             Use a plain name if ssh config has a block.
  --no-probe-ssh-config          Do not look in ssh config.
  --retry-after <dur>            Backoff before retrying a failed Scope.
  --stale-after <dur>            Age at which a Scope's data is Stale.
  --tile-flow <name>             How the Host detail flows Source tiles.
  --warn-stale                   Warn on a terminal about Stale data.
  --no-warn-stale                Do not warn.

EXIT CODES:
  0    Ok.
  1    Error, missing or invalid config, the Picker was cancelled, or exec
       lost its stdout or stderr.
  2    Usage error.
  3    No match.
  4    Several matches and no terminal to choose on.
  5    Sync finished but a Scope failed.
  6    exec: a Host did not succeed (the Remote command failed, it was
       unreachable, or it timed out).
  130  Interrupted.

MORE:
    Run hh exec --help for the options of hh exec.
    Documentation:
      ` + buildinfo.Repo + `/blob/main/docs/usage.md
`

const execHelp = `Run a command on every Host a Query matches, with the system ssh.

USAGE:
    hh exec [options] <terms...> -- <remote command...>

    The terms are a Query, as in {hh search}; {user@} on the first one connects as
    that user. The remote command is every word after the first {--}, each one
    an argument to ssh. Options go before the {--}.

EXAMPLES:
    Run {uname -r} on every Host matching web, and print each line a Host
    prints with the Host's name in front.

      hh exec web -- uname -r

    Print one report once every Host has ended: the Hosts that printed the
    same are together, the largest group first.

      hh exec -j web -- uname -r

    Show how a file differs across Hosts: each group's stdout as a diff
    against the biggest group's, with Hosts named by their short names.

      hh exec -j --diff -t web -- cat /etc/hosts

    Connect as admin, one Host at a time, and end any Host that is still
    running after two minutes.

      hh exec -m 1 --timeout 2m admin@web -- uptime

    Restart a service one Host at a time, stopping at the first failure.

      hh exec -m 1 --fail-fast web -- sudo systemctl restart nginx

    Print the ssh line for each Host that matches, and run nothing.

      hh exec --dry-run web -- uptime

OPTIONS:
  -a, --anonymous            Hide the {"[host] "} prefix, defaults to false.
                             Not with {--group} or {--join}.
  -g, --group                Group output under a {"==> host <=="} heading
                             shown when output switches Host.
  -h, --help                 Print this message and exit.
  -j, --join                 Print one report once every Host has ended,
                             grouping the Hosts that ended alike (same exit
                             status, stdout and stderr). Not with {--group}.
  -m, --max-jobs <num>       Max Hosts to run at once, defaults to 100.
  -t, --trim                 Show each Host as the shortest dot-separated
                             prefix of its name that no other Host in the
                             run shares, defaults to false.
  --addr <kind|address>      Address to reach each Host at: internal,
                             external or name; or one literal address, for
                             a Query that matches one Host.
  --config <file>            Config file, defaults to {~/.config/hh/config.toml}
                             (or {$HH_CONFIG}).
  --dry-run                  Print each ssh line and run nothing.
  --fail-fast                After a Host fails (its retries used up), start
                             no more Hosts. Running Hosts finish; the rest
                             are reported as skipped.
  --probe                    Check the ssh config for a block of its own for
                             every Host name. By default a name that a
                             {Match host ... exec} line covers is not
                             checked. Use it when such a Host is unreachable
                             and should have been reached at its Address.
  --retries <num>            Start ssh again, up to num more times, on a Host
                             where it exited 255 or could not start, defaults
                             to 3. Use 0 for a command that is unsafe to run
                             twice: a Remote command can exit 255 too.
  --retry-delay <dur>        Wait before the first retry, doubling for each
                             one (with some jitter), defaults to 1s.
  --timeout <dur>            End a Host still running after dur (30s, 2m),
                             defaults to off.

JOIN OPTIONS: (with --join)
  -d, --diff                 Show each group's stdout as a diff against the
                             biggest group's, defaults to false.
  -1, --one-per-line         List a group's Hosts one to a line, on a
                             terminal too (it is columns there).

SSH OPTIONS: (passed to ssh)
  -o, --option <key=val>     An ssh option, as {-o key=val}. May be repeated.
  -q, --quiet                Run ssh in quiet mode: no {"Permanently added"}
                             warnings, but no error text either.

ENVIRONMENT: (output is coloured on a terminal)
  NO_COLOR                   Any value that is not empty turns colour off.
  CLICOLOR_FORCE=1           Keep colour through a pipe, as in | {less -R}.

EXIT CODES:
  0    Every Host succeeded.
  1    Error, missing or invalid config, or hh lost its stdout or stderr.
  2    Usage error.
  3    No match.
  6    A Host did not succeed: it failed, was unreachable or timed out.
  130  Interrupted.

MORE:
    The Setting options of {hh --help} work here too.
    Send {SIGUSR1} (on macOS also {Ctrl-T}) for a status report on stderr; the
    run goes on.
    Documentation:
      ` + buildinfo.Repo + `/blob/main/docs/usage.md#exec
`
