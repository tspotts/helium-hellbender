package cli

import (
	"strings"
	"testing"
)

// The value of --addr and -o is a word that is not a flag and not empty: an
// address or an ssh option never starts with "-", and an empty one is almost
// always an unset shell variable (--addr "$ADDR"), which would skip the
// one-address guard and run on every Host. A usage error names the flag.
func TestExecRejectsAnEmptyOrFlagShapedValue(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		flag string
	}{
		{"--addr with an empty value", []string{"--addr", ""}, "--addr"},
		{"--addr= with nothing after it", []string{"--addr="}, "--addr"},
		{"--addr taking the next flag", []string{"--addr", "--dry-run"}, "--addr"},
		{"-o with an empty value", []string{"-o", ""}, "-o"},
		{"--option= with nothing after it", []string{"--option="}, "--option"},
		{"-o taking the next flag", []string{"-o", "--dry-run"}, "-o"},
	} {
		t.Run(c.name, func(t *testing.T) {
			args := append([]string{"exec", "web-01", "--dry-run"}, c.args...)
			args = append(args, "--", "id")
			code, out, errs := connectWith(args...)
			if code != ExitUsage || out != "" || !strings.Contains(errs, c.flag) || !strings.Contains(errs, "needs a value") {
				t.Errorf("code %d out %q err %q, want a usage error naming %s", code, out, errs, c.flag)
			}
		})
	}
}

// -m takes a number, as its error says: strconv.Atoi would read "+2" as 2.
func TestExecMaxJobsTakesDigitsOnly(t *testing.T) {
	code, _, errs := connectWith("exec", "web-01", "--dry-run", "-m", "+2", "--", "id")
	if code != ExitUsage || !strings.Contains(errs, "-m") {
		t.Errorf("code %d err %q, want a usage error naming -m", code, errs)
	}
}
