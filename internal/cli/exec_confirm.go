package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/connect"
)

// maxListedHosts is how many Host labels the question names; the rest are counted.
const maxListedHosts = 10

// confirmExec asks, on stderr, whether to run the Remote command on the Hosts
// named by labels, and reads the answer from stdin. It reports whether to run.
// ADR 0020: an Exec always asks on a terminal, whatever the Host count.
func (a *app) confirmExec(remote, labels []string) bool {
	noun := "Hosts"
	if len(labels) == 1 {
		noun = "Host"
	}
	fmt.Fprintf(a.err, "Remote command: %s\n%d %s:\n", connect.ShellLine(remote), len(labels), noun)
	for _, l := range labels[:min(len(labels), maxListedHosts)] {
		fmt.Fprintf(a.err, "  %s\n", l)
	}
	if len(labels) > maxListedHosts {
		fmt.Fprintf(a.err, "  +%d more\n", len(labels)-maxListedHosts)
	}
	fmt.Fprintf(a.err, "Run on %d %s? [y/N] ", len(labels), noun)
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		// The end of input, so no Enter moved the cursor off the question.
		fmt.Fprintln(a.err)
	}
	answer = strings.TrimSpace(answer)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
}
