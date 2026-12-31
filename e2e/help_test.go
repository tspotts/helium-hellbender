package e2e

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// The help is laid out as sshp's is: a banner, then sections whose headings are
// capitals with a colon, then options in two aligned columns. These tests hold
// that shape, so a section added later has to keep it.

// headingRE matches a section heading: capitals and spaces at the left margin,
// then a colon. A note may follow it ("SSH OPTIONS: (passed to ssh)").
var headingRE = regexp.MustCompile(`^([A-Z][A-Z ]*[A-Z]):`)

// sectionsOf is the headings of a help page, in order.
func sectionsOf(page string) []string {
	var names []string
	for _, l := range lines(page) {
		if m := headingRE.FindStringSubmatch(l); m != nil {
			names = append(names, m[1])
		}
	}
	return names
}

// helpSection is the lines under heading, up to the next heading, without the blank
// line that ends it.
func helpSection(t *testing.T, page, heading string) []string {
	t.Helper()
	var body []string
	in := false
	for _, l := range lines(page) {
		if m := headingRE.FindStringSubmatch(l); m != nil {
			if in {
				break
			}
			in = m[1] == heading
			continue
		}
		if in {
			body = append(body, l)
		}
	}
	for len(body) > 0 && body[len(body)-1] == "" {
		body = body[:len(body)-1]
	}
	if !in {
		t.Fatalf("no %s section in:\n%s", heading, page)
	}
	return body
}

var overviewSections = []string{"USAGE", "COMMANDS", "EXAMPLES", "OPTIONS", "SETTING OPTIONS", "EXIT CODES", "MORE"}

var execSections = []string{"USAGE", "EXAMPLES", "OPTIONS", "JOIN OPTIONS", "SSH OPTIONS", "ENVIRONMENT", "EXIT CODES", "MORE"}

func TestHelpIsSectionedLikeSshp(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for name, c := range map[string]struct {
		args []string
		want []string
	}{
		"hh --help":      {[]string{"--help"}, overviewSections},
		"hh exec --help": {[]string{"exec", "--help"}, execSections},
	} {
		r := e.run(c.args...)
		if r.code != 0 || r.stderr != "" {
			t.Errorf("%s: %+v", name, r)
		}
		if got := sectionsOf(r.stdout); !slices.Equal(got, c.want) {
			t.Errorf("%s: sections = %q, want %q", name, got, c.want)
		}
	}
}

// Both pages open with the Wordmark's art, the version and where the source is,
// as sshp's open with its own.
func TestHelpOpensWithTheBanner(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	version := strings.Fields(e.run("--version").stdout)[2]
	for _, args := range [][]string{{"--help"}, {"exec", "--help"}} {
		page := e.run(args...).stdout
		top := strings.Join(lines(page)[:6], "\n")
		for _, want := range []string{" _     _", `| '_ \| '_ \`, "(v" + strings.TrimPrefix(version, "v") + ")", "Source: https://github.com/tspotts/helium-hellbender", "MIT License"} {
			if !strings.Contains(top, want) {
				t.Errorf("hh %v: the first lines lack %q:\n%s", args, want, top)
			}
		}
	}
}

// Nothing wraps on an 80-column terminal.
func TestHelpFitsEightyColumns(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, args := range [][]string{{"--help"}, {"exec", "--help"}} {
		for _, l := range lines(e.run(args...).stdout) {
			if n := utf8.RuneCountInString(l); n > 80 {
				t.Errorf("hh %v: a line is %d columns: %q", args, n, l)
			}
		}
	}
}

// In every table the descriptions start in one column, and a description that
// wraps carries on in that column, so the page reads as two columns.
func TestHelpTablesAlignTheirDescriptions(t *testing.T) {
	t.Parallel()
	gap := regexp.MustCompile(`\S {2,}\S`)
	e := newEnv(t)
	for _, c := range []struct {
		args     []string
		sections []string
	}{
		{[]string{"--help"}, []string{"COMMANDS", "OPTIONS", "SETTING OPTIONS", "EXIT CODES"}},
		{[]string{"exec", "--help"}, []string{"OPTIONS", "JOIN OPTIONS", "SSH OPTIONS", "ENVIRONMENT", "EXIT CODES"}},
	} {
		page := e.run(c.args...).stdout
		for _, name := range c.sections {
			col := -1
			for _, l := range helpSection(t, page, name) {
				if l == "" {
					continue
				}
				if !strings.HasPrefix(l, "  ") {
					t.Errorf("hh %v, %s: %q is not indented two spaces", c.args, name, l)
					continue
				}
				indent := len(l) - len(strings.TrimLeft(l, " "))
				at := -1
				if indent == 2 {
					// An entry: its description starts after the first run of spaces.
					loc := gap.FindStringIndex(l)
					if loc == nil {
						continue // the spec is too long: the description is on the next line
					}
					at = loc[1] - 1
				} else {
					at = indent // a continuation line
				}
				if col < 0 {
					col = at
				}
				if at != col {
					t.Errorf("hh %v, %s: description column %d, others %d: %q", c.args, name, at, col, l)
				}
			}
		}
	}
}

// helpExamples is the commands in a page's EXAMPLES section: the lines indented
// six spaces, under the sentence (indented four) that says what they do.
func helpExamples(t *testing.T, page string) []string {
	t.Helper()
	var cmds []string
	for _, l := range helpSection(t, page, "EXAMPLES") {
		if cmd, ok := strings.CutPrefix(l, "      hh"); ok {
			cmds = append(cmds, "hh"+cmd)
		}
	}
	if len(cmds) < 3 {
		t.Fatalf("found %d examples, want at least 3, in:\n%s", len(cmds), page)
	}
	return cmds
}

// An example that does not run is worse than none. Each is run for real, with
// --dry-run where it would connect or run ssh, and none may be a usage error.
func TestHelpExamplesRun(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "web-01.example.internal\nweb-02.example.internal\n"))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	commands := []string{"search", "sync", "sources", "sample", "config", "clear-cache", "completion", "init", "example-config", "version"}
	for _, args := range [][]string{{"--help"}, {"exec", "--help"}} {
		for _, ex := range helpExamples(t, e.run(args...).stdout) {
			if strings.ContainsAny(ex, `'"`) {
				t.Fatalf("the example %q has quotes, which this test would pass on literally", ex)
			}
			for _, cmd := range strings.Split(ex, " && ") {
				words := strings.Fields(cmd)
				if words[0] != "hh" {
					t.Fatalf("the example %q does not start with hh", cmd)
				}
				words = words[1:]
				if len(words) == 0 {
					continue // bare hh opens the Picker, which needs a terminal
				}
				switch {
				case words[0] == "exec":
					words = slices.Insert(words, 1, "--dry-run")
				case !slices.Contains(commands, words[0]):
					// a Query: connect, and only print the ssh line
					at := slices.Index(words, "--")
					if at < 0 {
						at = len(words)
					}
					words = slices.Insert(words, at, "--dry-run")
				}
				r := e.runC(words...)
				want := []int{0, 3, 4} // a Query may match nothing, or several
				if words[0] == "exec" {
					want = []int{0}
				}
				if !slices.Contains(want, r.code) {
					t.Errorf("%q (as hh %v) exited %d, want one of %v: %+v", cmd, words, r.code, want, r)
				}
			}
		}
	}
}

// -h and --help give exec its own page wherever they stand before the --, and a
// -h after it is the Remote command's.
func TestExecHelpIsItsOwnPage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want := e.run("exec", "--help")
	if want.code != 0 || want.stderr != "" {
		t.Fatalf("%+v", want)
	}
	contains(t, want.stdout, "hh exec [options] <terms...> -- <remote command...>")
	notContains(t, want.stdout, "COMMANDS:")
	notContains(t, want.stdout, "SETTING OPTIONS:")
	for _, args := range [][]string{
		{"exec", "-h"},
		{"exec", "web", "-j", "--help"},
		{"--help", "exec"},
		{"--config", e.config, "exec", "--help"},
		{"--stale-after", "1h", "exec", "--help"},
	} {
		if got := e.run(args...); got != want {
			t.Errorf("hh %v printed something else:\n%+v", args, got)
		}
	}
}

func TestHelpAfterTheDoubleDashIsTheRemoteCommands(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("a.ini", "web-01.example.internal\n"))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	r := e.runC("exec", "web", "--dry-run", "--", "ls", "-h")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "ls -h")
	notContains(t, r.stdout, "USAGE:")
}

// Any other command's --help is the overview, which holds each command's flags.
func TestOtherCommandsHelpIsTheOverview(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want := e.run("--help")
	for _, args := range [][]string{{"sync", "--help"}, {"search", "-h"}, {"sources", "--help"}} {
		if got := e.run(args...); got != want {
			t.Errorf("hh %v printed something else:\n%+v", args, got)
		}
	}
}

// The overview says what exec is in a line or two and sends the reader to its
// page; its flags are not repeated there.
func TestOverviewLeavesExecsFlagsToItsPage(t *testing.T) {
	t.Parallel()
	page := newEnv(t).run("--help").stdout
	contains(t, page, "hh exec --help")
	for _, flag := range []string{"--one-per-line", "--diff", "--timeout", "--anonymous", "--max-jobs", "--option"} {
		notContains(t, page, flag)
	}
	// The exec entry runs from its own line to the next entry's.
	cmds := helpSection(t, page, "COMMANDS")
	start := slices.IndexFunc(cmds, func(l string) bool { return strings.HasPrefix(l, "  exec ") })
	if start < 0 {
		t.Fatalf("no exec entry in COMMANDS:\n%s", page)
	}
	end := len(cmds)
	for i := start + 1; i < len(cmds); i++ {
		if strings.HasPrefix(cmds[i], "  ") && !strings.HasPrefix(cmds[i], "   ") {
			end = i
			break
		}
	}
	if n := end - start; n > 4 {
		t.Errorf("exec takes %d lines in COMMANDS, want at most 4:\n%s", n, strings.Join(cmds[start:end], "\n"))
	}
}

// Every option exec takes is on its page in both its forms, and the options
// that need a value show it.
func TestExecHelpListsEveryOption(t *testing.T) {
	t.Parallel()
	page := newEnv(t).run("exec", "--help").stdout
	for _, want := range []string{
		"-a, --anonymous", "-g, --group", "-j, --join", "-m, --max-jobs <num>",
		"-t, --trim", "-o, --option <key=val>", "-q, --quiet",
		"--addr <", "-d, --diff", "--dry-run", "-1, --one-per-line", "--timeout <dur>",
		"--fail-fast", "--retries <num>", "--retry-delay <dur>", "SIGUSR1",
	} {
		contains(t, page, want)
	}
	// --diff and --one-per-line only apply with --join, so they sit under it.
	join := strings.Join(helpSection(t, page, "JOIN OPTIONS"), "\n")
	contains(t, join, "--diff")
	contains(t, join, "--one-per-line")
	ssh := strings.Join(helpSection(t, page, "SSH OPTIONS"), "\n")
	contains(t, ssh, "--option")
	contains(t, ssh, "--quiet")
}

// The exec page names the exit codes exec can end with, 6 above all.
func TestExecHelpListsItsExitCodes(t *testing.T) {
	t.Parallel()
	codes := map[string]string{}
	for _, l := range helpSection(t, newEnv(t).run("exec", "--help").stdout, "EXIT CODES") {
		if f := strings.Fields(l); len(f) > 1 && strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "   ") {
			codes[f[0]] = strings.Join(f[1:], " ")
		}
	}
	for _, code := range []string{"0", "2", "3", "6", "130"} {
		if codes[code] == "" {
			t.Errorf("exit code %s is not listed: %v", code, codes)
		}
	}
	contains(t, codes["6"], "timed out")
}
