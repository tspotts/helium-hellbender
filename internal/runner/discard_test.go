package runner

import "testing"

// By default a Result carries everything its job printed, so a caller that
// reports from Results (a Joined output) has it.
func TestResultKeepsTheOutputByDefault(t *testing.T) {
	results := Run([]Job{printer("job", 3)}, Options{})
	if got, want := string(results[0].Stdout), "line 0\nline 1\nline 2\n"; got != want {
		t.Errorf("Stdout = %q, want %q", got, want)
	}
}

// A caller that shows each line as it arrives and never looks at the Result's
// output sets DiscardOutput, so a Host that prints a lot, or keeps printing
// until --timeout, does not grow hh's memory. Every line still reaches OnLine.
func TestDiscardOutputKeepsNothingInTheResultButStillStreamsEveryLine(t *testing.T) {
	var streamed []Line
	results := Run([]Job{printer("job", 3)}, Options{
		DiscardOutput: true,
		OnLine:        func(l Line) { streamed = append(streamed, l) },
	})
	if len(streamed) != 3 || streamed[0].Text != "line 0" || streamed[2].Text != "line 2" {
		t.Errorf("OnLine got %+v, want the three lines", streamed)
	}
	if r := results[0]; r.Kind != Succeeded || len(r.Stdout) != 0 || len(r.Stderr) != 0 {
		t.Errorf("Result = %+v, want it to succeed and carry no output", r)
	}
}
