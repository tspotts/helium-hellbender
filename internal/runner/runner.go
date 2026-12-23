// Package runner runs a list of jobs, each an external process, all at once and
// reports how each ended. It knows nothing of Hosts, Queries or ssh: a job is a
// label and an argv.
package runner

import (
	"errors"
	"os/exec"
	"sync"
)

// Job is one process to run. Label names it in output.
type Job struct {
	Label string
	Argv  []string
}

// Result is how one job ended.
type Result struct {
	Label string
	// Status is the process's exit status.
	Status int
}

// Run starts every job at once and returns a Result per job, in job order,
// once all have ended. A process's stdin is the null device.
func Run(jobs []Job) []Result {
	results := make([]Result, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = runOne(j)
		}()
	}
	wg.Wait()
	return results
}

func runOne(j Job) Result {
	res := Result{Label: j.Label}
	// With Stdin nil, exec reads from the null device, so a prompt cannot wait
	// on anything.
	err := exec.Command(j.Argv[0], j.Argv[1:]...).Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.Status = ee.ExitCode()
	}
	return res
}
