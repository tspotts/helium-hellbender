package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/connect"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/runner"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// defaultRetries is how many more times an Exec starts ssh for a Host where it
// exited 255, unless --retries says otherwise.
const defaultRetries = 0

// defaultRetryDelay is the wait before the first retry unless --retry-delay says otherwise.
const defaultRetryDelay = 2 * time.Second

// defaultMaxJobs is how many Hosts an Exec runs, and resolves, at once unless -m
// says otherwise. On a fleet of 1,662 Hosts, 100 took 50 s where 50 took 73 s,
// and 150 and 200 took no less than 100.
const defaultMaxJobs = 100

// cmdExec runs `hh exec <terms...> [flags] -- <remote command...>`: the Terms
// are what precedes the first --, the Remote command every word after it (ADR
// 0020). It runs ssh once for each Host, or with --dry-run prints each ssh line.
func (a *app) cmdExec(args []string) int {
	// Colour is decided for each stream on the writer as it is, before the guard
	// below wraps it; --dry-run never colours its pasteable lines.
	a.outInk, a.errInk = newInk(a.out), newInk(a.err)
	a.outWidth = terminalWidth(a.out)
	// Signals are handled from the start, and every write is guarded: a write to
	// a closed stdout or stderr is an error and not a death by SIGPIPE, at any
	// point of the run (a Query warning, a dry run, the summary), and resolving a
	// Host can run ssh -G, which runs the user's Match exec commands and can take
	// a while, so a signal then must stop the probes and not end hh with
	// children behind it.
	stop := newExecStop()
	release := stop.watchSignals()
	defer release()
	a.out = stop.guardOutput(a.out, "stdout")
	a.err = stop.guardOutput(a.err, "stderr")
	return stop.exitCode(a.execRun(args, stop))
}

// exitCode is the exit code of an Exec that ended with code: 130 when a signal
// came at any point, even after the code was settled (the summary, or a dry
// run's lines, were being written), else 1 for a stream that closed wherever it
// happened (see execExitCode).
func (s *execStop) exitCode(code int) int {
	if s.signaled.Load() {
		return ExitInterrupted
	}
	if code != ExitInterrupted && s.closedStream() != "" {
		return ExitError
	}
	return code
}

// execRun is cmdExec once signals and output are in hand.
func (a *app) execRun(args []string, stop *execStop) int {
	// Terms are what precedes the first --, the Remote command what follows it.
	// Look for it first: a forgotten -- (hh exec web uname -r) should be told so,
	// not blamed on the -r.
	dash := slices.Index(args, "--")
	if dash < 0 {
		return a.usage("exec: missing --; write hh exec <terms...> -- <remote command...>")
	}
	before, remote := splitEquals(args[:dash]), args[dash+1:]

	var terms, options []string
	var addr string
	var output outputFlags
	dryRun, trim, quiet := false, false, false
	probeAll := false // --probe: probe the ssh config for every name
	maxJobs := defaultMaxJobs
	var timeout time.Duration // zero: no bound on a Host's run
	failFast := false
	retries := defaultRetries
	retryDelay := defaultRetryDelay
	for i := 0; i < len(before); i++ {
		switch arg := before[i]; arg {
		case "--dry-run":
			dryRun = true
		case "-t", "--trim":
			trim = true
		case "--fail-fast":
			failFast = true
		case "--probe":
			probeAll = true
		case "-q", "--quiet":
			quiet = true
		case "-a", "--anonymous":
			output.anonymous = true
		case "-g", "--group":
			output.group = true
		case "-j", "--join":
			output.join = true
		case "-1", "--one-per-line":
			output.onePerLine = true
		case "-d", "--diff":
			output.diff = true
		case "-o", "--option":
			value, code := a.execWord(before, i)
			if code != ExitOK {
				return code
			}
			options = append(options, value)
			i++
		case "-m", "--max-jobs":
			value, code := a.execValue(before, i)
			if code != ExitOK {
				return code
			}
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || strings.Trim(value, "0123456789") != "" { // Atoi takes "+2"
				return a.usage(fmt.Sprintf("exec: %s needs a number of at least 1, got %q", arg, value))
			}
			maxJobs = n
			i++
		case "--timeout":
			value, code := a.execValue(before, i)
			if code != ExitOK {
				return code
			}
			d, err := time.ParseDuration(value)
			switch {
			case err != nil:
				return a.usage(fmt.Sprintf("exec: --timeout needs a duration such as 30s or 2m, got %q", value))
			case d <= 0:
				return a.usage(fmt.Sprintf("exec: --timeout needs a duration above zero, got %q", value))
			}
			timeout = d
			i++
		case "--retries":
			value, code := a.execValue(before, i)
			if code != ExitOK {
				return code
			}
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || strings.Trim(value, "0123456789") != "" { // Atoi takes "+2"
				return a.usage(fmt.Sprintf("exec: --retries needs a number, 0 or more, got %q", value))
			}
			retries = n
			i++
		case "--retry-delay":
			value, code := a.execValue(before, i)
			if code != ExitOK {
				return code
			}
			d, err := time.ParseDuration(value)
			if err != nil || d < 0 {
				return a.usage(fmt.Sprintf("exec: --retry-delay needs a duration such as 500ms or 2s, got %q", value))
			}
			retryDelay = d
			i++
		case "--addr":
			value, code := a.execWord(before, i)
			if code != ExitOK {
				return code
			}
			addr = value
			if err := connect.CheckAddr(addr); err != nil {
				return a.usage(err.Error())
			}
			i++
		default:
			// -jq is -j -q: a cluster is replaced by its flags and read again. A
			// flag's value never gets here (its case takes the next word), so a value
			// such as -jq in `-o -jq` is not split (an -o or --addr value that starts
			// with "-" is a usage error, see execWord).
			if isShortCluster(arg) {
				flags, err := expandShort(arg)
				if err != nil {
					return a.usage(err.Error())
				}
				before = slices.Replace(before, i, i+1, flags...)
				i--
				continue
			}
			// A Term never starts with "-" (a hostname or a key:value cannot, and
			// Negation is "!"), and F3's guard of a -- before the Terms does not
			// carry over: here -- starts the Remote command.
			if isFlag(arg) {
				return a.usage(fmt.Sprintf("exec: unknown flag %q (a Term never starts with \"-\"; Negation is \"!\")", arg))
			}
			terms = append(terms, arg)
		}
	}
	switch {
	case len(terms) == 0:
		return a.usage("exec: no Terms before --; a Query is required")
	case len(remote) == 0:
		return a.usage("exec: nothing after --; a Remote command is required")
	// A blank command reaches ssh as no command at all.
	case strings.TrimSpace(strings.Join(remote, " ")) == "":
		return a.usage("exec: the Remote command is blank")
	}
	mode, err := output.mode()
	if err != nil {
		return a.usage(err.Error())
	}
	// user@ on the first Term names the ssh user, as in Connect.
	queryUser := ""
	if m := userAtQuery.FindStringSubmatch(terms[0]); m != nil {
		queryUser, terms[0] = m[1], m[2]
	}
	// A Query with no complete Term (blank, "name:", a lone "!") matches every
	// Host, so `hh exec "$query" -- reboot` with $query empty or half typed would
	// run on the whole fleet. A "!!" term is the exception: it is reported as a
	// warning and the run goes on (ADR 0020, TestExecReportsADoubleNegation...).
	if q := search.Parse(strings.Join(terms, " ")); !q.Constrains() && len(q.DoubleNegations()) == 0 {
		return a.usage("exec: the Query has no complete Term (blank, a field with no value, a lone \"!\"); it would match every Host")
	}
	// An empty Cache is filled by a Sync first, which can take long and does not
	// end on a signal. The signals are the Exec's, so it stops waiting for it
	// itself: hh ends with 130 and the Sync with it (its lock is an flock, which
	// the end of the process releases).
	type loadedHosts struct {
		loaded loadResult
		hosts  []model.Host
		code   int
	}
	loading := make(chan loadedHosts, 1)
	go func() {
		l, h, c := a.loadAndSearch(terms, true)
		loading <- loadedHosts{l, h, c}
	}()
	var load loadedHosts
	select {
	case load = <-loading:
	case <-stop.stop:
		return ExitInterrupted
	}
	loaded, hosts, code := load.loaded, load.hosts, load.code
	if code != ExitOK {
		return code
	}
	// A Query that does not mean what it looks like is reported as search does:
	// a mistyped "!" widens the Host set, and nothing asks before the run (ADR
	// 0020).
	for _, w := range queryWarnings(loaded.hosts, strings.Join(terms, " ")) {
		fmt.Fprintln(a.err, "hh: "+w)
	}
	if len(hosts) == 0 {
		return a.noMatch()
	}
	// A literal address is one address: every job would go to it, so a command
	// that is not safe to repeat would run on one machine as many times as there
	// are Hosts.
	if addr != "" && !model.ValidKind(addr) && len(hosts) > 1 {
		return a.usage(fmt.Sprintf("exec: --addr %s is one address, but the Query matches %d Hosts; use a kind (internal, external or name), or narrow the Query to one Host", addr, len(hosts)))
	}

	opts := connect.Options{
		Preference: a.cfg.Settings.AddressPreference,
		Addr:       addr,
		QueryUser:  queryUser,
	}
	// The probe is given the run's -o options, as Connect gives it its
	// passthrough, so a Match block that tests them applies. ExecArgv ignores
	// Passthrough, so this changes only the probe.
	for _, o := range options {
		opts.Passthrough = append(opts.Passthrough, "-o", o)
	}
	if a.cfg.Settings.ProbeSSHConfig {
		opts.Probe = func(argv []string) ([]byte, error) { return probeSSHUntil(stop.stop, argv) }
		// Every Host of the run has the same user@ and -o options, so the probe
		// of an unmatched name is the same for all of them: run it once.
		opts.Baseline = connect.NewBaseline()
		// A config with no block that can be specific to a name (Host * and
		// nothing else) has nothing for a per-name probe to find.
		opts.NoNameBlocks = connect.NoNameBlocks(sshConfigFiles(), opts.Passthrough)
		// A name that a `Match host ... exec` line covers is reached by name
		// without a probe, which would run that line's command for each Host.
		// --probe gives every name its probe.
		if !probeAll {
			opts.Cover = connect.NewHostCover(sshConfigFiles(), opts.Passthrough)
		}
	}
	// assumed[i] is set when Host i was reached by name without a probe.
	assumed := make([]atomic.Bool, len(hosts))
	// A job's label is the only name shown for its Host, so -t trims it here and
	// every presenter and the summary follow. The Host's own name is what Resolve
	// and ssh get.
	labels := make([]string, len(hosts))
	for i, h := range hosts {
		labels[i] = h.Name
	}
	if trim {
		labels = trimLabels(labels)
	}
	labels = tellApart(labels)
	// A Host with no Address becomes a job that is unreachable and starts no
	// process, so it is a Result like the others and does not stop them. Resolving
	// can run ssh -G, so up to maxJobs Hosts are resolved at a time: each probe can
	// take a fraction of a second, and a lower limit leaves the -m slots empty.
	resolve := func(i int) ([]string, error) {
		o := opts
		o.OnAssumed = func() { assumed[i].Store(true) }
		cmd, err := connect.Resolve(hosts[i], o)
		if err != nil {
			return nil, err
		}
		return connect.ExecArgv(cmd, quiet, options, remote), nil
	}
	jobs := make([]runner.Job, len(hosts))
	slots := make(chan struct{}, maxJobs)
	if dryRun {
		// Nothing is printed until every Host is resolved, so that the lines
		// come out in the order of the Hosts.
		var resolving sync.WaitGroup
		for i := range hosts {
			select {
			case slots <- struct{}{}:
			case <-stop.stop:
				// Stopped: no more probes.
				jobs[i] = runner.Job{Label: labels[i], Unreachable: errors.New("interrupted")}
				continue
			}
			resolving.Add(1)
			go func() {
				defer func() { <-slots; resolving.Done() }()
				argv, err := resolve(i)
				jobs[i] = runner.Job{Label: labels[i], Argv: argv, Unreachable: err}
			}()
		}
		resolving.Wait()

		// A signal that came while the Hosts were resolved has stopped the probes,
		// and what they would say is no answer.
		if stop.signaled.Load() {
			return ExitInterrupted
		}
		for _, j := range jobs {
			if j.Unreachable != nil {
				// A real Exec would have a failing Result for it.
				fmt.Fprintf(a.err, "%s: unreachable: %v\n", j.Label, j.Unreachable)
				code = ExitExecFailed
				continue
			}
			fmt.Fprintln(a.out, connect.ShellLine(j.Argv))
		}
		return code
	}
	// A run resolves a Host when its job starts (runner.Job.Prepare), so the first
	// Hosts run while the others are still being resolved. The job holds one of
	// the -m slots while it does, so at most -m are resolved at once.
	for i := range hosts {
		jobs[i] = runner.Job{Label: labels[i], Prepare: func() ([]string, error) {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-stop.stop:
				return nil, errors.New("interrupted")
			}
			return resolve(i)
		}}
	}

	// A failed write to stdout or stderr stops the run (guardOutput): the
	// presenters write to a.out and a.err and need no check of their own.
	ropts := runner.Options{
		Limit:   maxJobs,
		Timeout: timeout,
		// No mode reads a Result's output: line and group show every line as it
		// arrives, and join keeps its own bounded copy (Options.Tee). Keeping a
		// Host's whole output in memory would only let a chatty Host grow hh.
		DiscardOutput: true,
		// ssh exits 255 for its own failures, and a Remote command can exit 255
		// too; the two cannot be told apart, so 255 is unreachable.
		UnreachableStatus: sshFailureStatus,
		Report:            stop.report,
		OnReport:          a.printStatus,
		FailFast:          failFast,
		Retries:           retries,
		RetryDelay:        retryDelay,
		OnRetry:           a.announceRetry,
		Stop:              stop.stop,
		KillAfter:         execKillAfter(),
		Kill:              stop.kill,
	}
	// A request that came before the run began is about nothing yet.
	select {
	case <-stop.report:
	default:
	}
	p := a.presenter(mode, output)
	p.attach(&ropts)
	// overloaded[i] is set when ssh said Host i failed for want of capacity (see
	// overloadedLine), which no other route would have fixed. Options.OnLine calls
	// do not overlap, but the hint reads these after Run, so they are atomic.
	overloaded := make([]atomic.Bool, len(hosts))
	present := ropts.OnLine
	ropts.OnLine = func(l runner.Line) {
		if l.Stream == runner.Stderr && l.Job >= 0 && l.Job < len(overloaded) && overloadedLine(l.Text) {
			overloaded[l.Job].Store(true)
		}
		if present != nil {
			present(l)
		}
	}
	results := runner.Run(jobs, ropts)
	p.finish(results)
	// Any signal during the run makes it interrupted, even when every Host had
	// finished: output was still being drained, or the second signal gave up on a
	// write the reader was not taking, and what is printed may be cut short.
	interrupted := stop.signaled.Load()
	code = ExitOK
	if closed := stop.closedStream(); closed != "" && !interrupted {
		// Nothing more is printed to it, and the Results would only say that the
		// Hosts were interrupted. (If it is stderr that is closed, this is lost too.)
		fmt.Fprintf(a.err, "hh: exec: %s is closed; stopped the run\n", closed)
	} else {
		// A joined report on a terminal has just named every Host that failed.
		code = a.summarize(results, mode == modeJoin && a.outWidth > 0)
		a.hintProbe(results, assumed, overloaded)
	}
	// The summary and the message above are writes to stderr, which can fail
	// too (and nothing earlier says so), so what has closed is read last.
	return execExitCode(interrupted, stop.closedStream() != "", code)
}

// execExitCode is the exit code of an Exec that has run: 130 when a signal
// (Ctrl-C) interrupted a Host, else 1 when stdout or stderr was closed, else
// results, the code the Results give (0 or 6). A signal comes first because
// Ctrl-C in a pipeline ends the reader of stdout as well, so a closed stream can be the
// consequence of the interruption; only a reader that went away on its own
// (| head -1) is a 1 (ADR 0020).
func execExitCode(interrupted, outputGone bool, results int) int {
	switch {
	case interrupted:
		return ExitInterrupted
	case outputGone:
		return ExitError
	}
	return results
}

// The letters of exec's short flags, for reading -jq as -j -q. Keep them in
// step with the cases of cmdExec; the e2e tests of clusters use every letter.
const (
	switchLetters = "tqagjd1" // flags that stand alone (-1 is a digit, as in ls -1)
	valueLetters  = "om"      // flags that take a value
)

// isShortCluster reports whether arg is one dash and two or more letters (or
// the digit of -1), which getopt reads as several short flags: -jq.
func isShortCluster(arg string) bool {
	return strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && utf8.RuneCountInString(arg) > 2
}

// expandShort spells out a cluster: -jq is -j -q. As in getopt, a flag that
// takes a value ends the cluster, and its value is what remains of the word
// (-jm2 is -j -m 2) or, when nothing remains, the next word (-jm 2), which
// stays where it is. A letter that is no flag of exec is an error that names it.
func expandShort(word string) ([]string, error) {
	letters := word[1:]
	var flags []string
	for i, r := range letters {
		flag := "-" + string(r)
		switch {
		case strings.ContainsRune(switchLetters, r):
			flags = append(flags, flag)
		case strings.ContainsRune(valueLetters, r):
			flags = append(flags, flag)
			if rest := letters[i+utf8.RuneLen(r):]; rest != "" {
				flags = append(flags, rest)
			}
			return flags, nil
		default:
			return nil, fmt.Errorf("exec: unknown flag %q in %q (a Term never starts with \"-\"; Negation is \"!\")", flag, word)
		}
	}
	return flags, nil
}

// valueFlags are the long flags of exec that take a value.
var valueFlags = []string{"--option", "--max-jobs", "--timeout", "--retries", "--retry-delay", "--addr"}

// splitEquals turns --flag=value into --flag value for the flags that take a
// value, as the Setting flags accept it.
func splitEquals(args []string) []string {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		if name, value, ok := strings.Cut(arg, "="); ok && slices.Contains(valueFlags, name) {
			out = append(out, name, value)
			continue
		}
		out = append(out, arg)
	}
	return out
}

// flagValue is the word after the flag at args[i]; it is an error when the flag
// is the last word.
func flagValue(args []string, i int) (string, error) {
	if i+1 >= len(args) {
		return "", fmt.Errorf("exec: %s needs a value", args[i])
	}
	return args[i+1], nil
}

// execValue reads the value of the flag at args[i] for cmdExec. A missing value
// is a usage error: the second result is then its exit code, else ExitOK.
func (a *app) execValue(args []string, i int) (string, int) {
	value, err := flagValue(args, i)
	if err != nil {
		return "", a.usage(err.Error())
	}
	return value, ExitOK
}

// execWord is execValue for a flag whose value is a word: an address, or an ssh
// option. Neither is empty (an unset $ADDR is, and an empty --addr would skip
// the one-address guard) or starts with "-" (the next flag, taken as the value).
func (a *app) execWord(args []string, i int) (string, int) {
	value, code := a.execValue(args, i)
	if code != ExitOK {
		return "", code
	}
	if value == "" || isFlag(value) {
		return "", a.usage(fmt.Sprintf("exec: %s needs a value, got %q", args[i], value))
	}
	return value, ExitOK
}

// sshFailureStatus is the exit status ssh uses for its own errors.
const sshFailureStatus = 255

// summarize prints, on stderr, how many Hosts succeeded and a line for each
// that did not and why, and returns the exit code: 0 when every Result
// succeeded, 6 when any did not.
//
// reported is for a Joined output that is on a terminal: the report names the
// Hosts that failed, group by group, with their status and their stderr, so the
// summary only counts them ("2 failed") and leaves out their lines. It keeps the
// line of a Host the report cannot explain, one that never ran (no Address, or
// no ssh), because that reason is only here. With the report in a file or a
// pipe it is not on the screen, and every Host that failed keeps its line.
func (a *app) summarize(results []runner.Result, reported bool) int {
	k := a.errInk
	var failed, lines, retried []string
	skipped := 0
	for _, r := range results {
		if r.Kind == runner.Skipped {
			// Not a failure, and not on any report: this is where it is said.
			skipped++
			lines = append(lines, k.paint(cyan, r.Label)+": "+k.paint(red, failureReason(r)))
			continue
		}
		if r.Kind == runner.Succeeded {
			if r.Attempts > 1 {
				retried = append(retried, k.paint(cyan, r.Label)+": succeeded after "+strconv.Itoa(r.Attempts)+" attempts")
			}
			continue
		}
		reason := failureReason(r)
		if r.Attempts > 1 {
			reason += " (" + strconv.Itoa(r.Attempts) + " attempts)"
		}
		line := k.paint(cyan, r.Label) + ": " + k.paint(red, reason)
		failed = append(failed, line)
		if !reported || (r.Kind == runner.Unreachable && r.Reason != "") || r.Attempts > 1 {
			lines = append(lines, line)
		}
	}
	lines = append(lines, retried...)
	noun := "Hosts"
	if len(results) == 1 {
		noun = "Host"
	}
	// The count of successes is green only when it is all of them.
	ok := len(results) - len(failed) - skipped
	succeeded := k.paint(green, strconv.Itoa(ok))
	if len(failed) > 0 {
		succeeded = k.paint(red, strconv.Itoa(ok))
	}
	fmt.Fprintf(a.err, "hh: %s %s, %s succeeded", k.paint(magenta, strconv.Itoa(len(results))), noun, succeeded)
	if reported && len(failed) > 0 {
		fmt.Fprintf(a.err, ", %s failed", k.paint(red, strconv.Itoa(len(failed))))
	}
	if skipped > 0 {
		fmt.Fprintf(a.err, ", %s skipped", k.paint(magenta, strconv.Itoa(skipped)))
	}
	fmt.Fprintln(a.err)
	for _, l := range lines {
		fmt.Fprintln(a.err, l)
	}
	if len(failed) > 0 {
		return ExitExecFailed
	}
	return ExitOK
}

// hintProbe tells, after the summary, when --probe is the thing to try: some
// Hosts were reached by name without a probe (a Match host exec line covers
// them) and did not connect. For a Host whose exec fails, the probe would have
// used its Address. A Host that ssh said was overloaded is left out: its
// Address would have been as busy.
func (a *app) hintProbe(results []runner.Result, assumed, overloaded []atomic.Bool) {
	n := 0
	for i, r := range results {
		if r.Kind == runner.Unreachable && i < len(assumed) && assumed[i].Load() && (i >= len(overloaded) || !overloaded[i].Load()) {
			n++
		}
	}
	if n == 0 {
		return
	}
	noun, verb := "Hosts were", "them"
	if n == 1 {
		noun, verb = "Host was", "it"
	}
	fmt.Fprintf(a.err, "hh: %d unreachable %s reached by name without probing the ssh config, because a Match host ... exec line covers %s. If one should have used its Address, run it again with --probe.\n", n, noun, verb)
}

// overloadedLine reports whether a line ssh printed on stderr says the
// connection started and was then cut or stalled: the server or the path had no
// capacity (sshd MaxStartups, a busy jump host, a proxy that is slow to answer).
// A route that fails is refused, has no name or has no path; these are not.
func overloadedLine(line string) bool {
	for _, s := range []string{
		"timed out during banner exchange",
		"Connection closed by",
		"Connection reset by",
		"kex_exchange_identification",
	} {
		if strings.Contains(line, s) {
			return true
		}
	}
	return false
}

// failureReason says in a few words why a Host's Result is not success.
func failureReason(r runner.Result) string {
	switch {
	case r.Kind == runner.Interrupted:
		return "interrupted"
	case r.Kind == runner.Skipped:
		return "skipped (--fail-fast)"
	case r.Kind == runner.Unreachable && r.Reason != "":
		return "unreachable: " + r.Reason
	case r.Kind == runner.Unreachable:
		return "unreachable"
	case r.Reason != "":
		return r.Reason // ended by a signal
	}
	return fmt.Sprintf("exited %d", r.Status)
}

// announceRetry says on stderr, in every output mode, that a Host is about to
// be tried again: "[web1] retrying (2/3): ssh exited 255".
func (a *app) announceRetry(r runner.Retry) {
	why := fmt.Sprintf("ssh exited %d", r.Status)
	if r.Reason != "" {
		why = "ssh could not be started: " + r.Reason
	}
	fmt.Fprintf(a.err, "%s retrying (%d/%d): %s\n", a.errInk.paint(cyan, "["+r.Label+"]"), r.N, r.Of, why)
}

// printLine is line mode: each line a Host printed becomes "[label] line" on
// the stream it came from, or just "line" when anonymous (-a). It is one Write
// per line, so a line is never mixed with another's, and nothing waits for more
// output before it is shown.
func (a *app) printLine(l runner.Line, anonymous bool) {
	w, k := a.out, a.outInk
	if l.Stream == runner.Stderr {
		w, k = a.err, a.errInk
	}
	text := k.stream(l.Stream, l.Text)
	if anonymous {
		fmt.Fprintf(w, "%s\n", text)
		return
	}
	fmt.Fprintf(w, "%s %s\n", k.paint(cyan, "["+l.Label+"]"), text)
}
