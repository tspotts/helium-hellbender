package e2e

import "testing"

func TestHelpDescribesSampleAndItsFlags(t *testing.T) {
	t.Parallel()
	out := newEnv(t).run("--help").stdout
	for _, want := range []string{"sample <source>", "--count", "--host", "--scope"} {
		contains(t, out, want)
	}
}

func TestCompletionScriptsOfferSampleAndItsFlags(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"zsh", "bash"} {
		out := newEnv(t).run("completion", shell).stdout
		for _, want := range []string{"sample", "--count", "--host", "--scope"} {
			contains(t, shell+" script: "+out, want)
		}
	}
}
