package cli

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/picker"
)

func cancelPicker(picker.Model) (picker.Action, error) {
	return picker.Action{Kind: picker.ActionCancel}, nil
}

// namesOf is the lines of out, without the final newline.
func namesOf(out string) []string {
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// The default is the Names list: one FQDN to a line, nothing else, so it pipes.
func TestSearchPrintsTheNamesListByDefault(t *testing.T) {
	pickerEnv(t, cancelPicker)
	code, out, errs := connectWith("search", "example")
	if code != ExitOK {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	lines := namesOf(out)
	if len(lines) != 3 {
		t.Fatalf("lines = %q, want one for each of the 3 Hosts", lines)
	}
	for _, l := range lines {
		if !strings.HasSuffix(l, ".example.com") || strings.ContainsAny(l, " \t") {
			t.Errorf("line %q is not a bare FQDN", l)
		}
	}
	if strings.Contains(out, "NAME") || strings.Contains(out, "ADDRESS") || strings.Contains(out, "SOURCES") {
		t.Errorf("the Names list has a header: %q", out)
	}
}

// --long, or -l, is the Long listing: the table with its header.
func TestSearchLongPrintsTheTable(t *testing.T) {
	pickerEnv(t, cancelPicker)
	for _, flag := range []string{"--long", "-l"} {
		code, out, errs := connectWith("search", flag, "web1")
		if code != ExitOK {
			t.Fatalf("%s: code %d, stderr %q", flag, code, errs)
		}
		lines := namesOf(out)
		if len(lines) != 2 {
			t.Fatalf("%s: lines = %q", flag, lines)
		}
		if got := strings.Join(strings.Fields(lines[0]), " "); got != "NAME ADDRESS SOURCES" {
			t.Errorf("%s: header = %q", flag, got)
		}
		if got := strings.Join(strings.Fields(lines[1]), " "); got != "web1.example.com 10.0.0.5 inv" {
			t.Errorf("%s: row = %q", flag, got)
		}
	}
}

// The flag may come after the query, as --json can.
func TestSearchLongMayFollowTheQuery(t *testing.T) {
	pickerEnv(t, cancelPicker)
	_, out, _ := connectWith("search", "web1", "--long")
	if !strings.HasPrefix(out, "NAME") {
		t.Errorf("out = %q, want the Long listing", out)
	}
}

// --long and --json ask for two different formats, so it is a usage error and
// prints nothing on stdout.
func TestSearchLongWithJSONIsAUsageError(t *testing.T) {
	pickerEnv(t, cancelPicker)
	code, out, errs := connectWith("search", "--long", "--json", "web1")
	if code != ExitUsage || out != "" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
	if !strings.Contains(errs, "--long") || !strings.Contains(errs, "--json") {
		t.Errorf("stderr %q should name both flags", errs)
	}
}

// With no terminal, several matches print the candidates as the Names list on
// stdout and the count on stderr, and exit ExitMany.
func TestSeveralMatchesWithoutATerminalPrintTheNamesList(t *testing.T) {
	pickerEnv(t, cancelPicker)
	isTTY = func() bool { return false }
	code, out, errs := connectWith("example")
	if code != ExitMany {
		t.Fatalf("code %d, want ExitMany", code)
	}
	lines := namesOf(out)
	if len(lines) != 3 {
		t.Fatalf("lines = %q", lines)
	}
	for _, l := range lines {
		if strings.ContainsAny(l, " \t") {
			t.Errorf("line %q is not a bare FQDN", l)
		}
	}
	if !strings.Contains(errs, "3 hosts match; refine the query") {
		t.Errorf("stderr = %q", errs)
	}
}
