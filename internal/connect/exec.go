package connect

import "strings"

// execDefaults are the ssh options hh puts on every Exec so that no child
// waits on a prompt or on a dead Host, and so that the user's ssh config cannot
// change the shape of the session: RequestTTY=no keeps a terminal off the
// command (stdout and stderr stay apart and the bytes are the command's), and
// RemoteCommand=none keeps a RemoteCommand of the config from clashing with the
// command hh gives ("Cannot execute command-line and remote command."). The
// user's own -o replaces one.
var execDefaults = []string{"BatchMode=yes", "ConnectTimeout=10", "RequestTTY=no", "RemoteCommand=none"}

// ExecArgv is the ssh argv for one Host of an Exec:
//
//	ssh [-q] <-o options> -- [user@]<target> <remote words...>
//
// quiet puts ssh's own -q first: ssh then leaves out its warnings and
// diagnostics, such as "Permanently added ... to the list of known hosts".
// options are the user's `key=val` words, each passed as its own -o. ssh keeps
// the first value it sees for an option and compares names without regard to
// case, so a default is left out whenever an option of the user's sets the same
// key; the user's options follow the remaining defaults in the order given. The
// user typed with the Query (c.User) always wins, as in Connect: an option of
// the user's that sets User would come before it on the command line, and ssh
// keeps the first, so it is left out.
//
// The -- ends ssh's options before the target. Without it ssh also reads
// options that come after the target, so a Remote command that starts with a
// dash would be read as ssh's own.
//
// It is not Command.Argv: Connect's passthrough words are ssh arguments and
// follow the target on purpose, so c.Passthrough is ignored here.
func ExecArgv(c Command, quiet bool, options, remote []string) []string {
	argv := []string{"ssh"}
	if quiet {
		argv = append(argv, "-q")
	}
	for _, d := range execDefaults {
		if !setsOption(options, optionKey(d)) {
			argv = append(argv, "-o", d)
		}
	}
	for _, o := range options {
		if c.User != "" && strings.EqualFold(optionKey(o), "User") {
			continue
		}
		argv = append(argv, "-o", o)
	}
	target := c.Target
	if c.User != "" {
		target = c.User + "@" + target
	}
	argv = append(argv, "--", target)
	return append(argv, remote...)
}

// ShellLine renders argv as a shell line that runs the same argv when pasted:
// each word is quoted where the shell would otherwise split or expand it.
func ShellLine(argv []string) string {
	parts := make([]string, len(argv))
	for i, p := range argv {
		parts[i] = shellQuote(p)
	}
	return strings.Join(parts, " ")
}

// optionKey is the option's name: what comes before the "=" or the space of a
// `-o` word (ssh takes both `Key=val` and `Key val`).
func optionKey(o string) string {
	o = strings.TrimSpace(o)
	if i := strings.IndexAny(o, "= \t"); i >= 0 {
		return o[:i]
	}
	return o
}

func setsOption(options []string, key string) bool {
	for _, o := range options {
		if strings.EqualFold(optionKey(o), key) {
			return true
		}
	}
	return false
}
