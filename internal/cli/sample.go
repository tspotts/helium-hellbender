package cli

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/sample"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// defaultSampleCount is how many Hosts `hh sample` keeps without --count.
const defaultSampleCount = 3

// samplesDir is where Samples live: beside the Cache but outside it, so
// clear-cache leaves them alone.
func samplesDir() string { return filepath.Join(filepath.Dir(cachePath()), "samples") }

// cmdSample runs `hh sample <source> [--count N] [--host NAME] [--scope SCOPE]`.
// It fetches the Source live, saves the Sample and prints every path of it.
// It never touches the Cache.
func (a *app) cmdSample(args []string) int {
	req := syncer.SampleRequest{Count: defaultSampleCount}
	name := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		flag, val, hasVal := strings.Cut(arg, "=")
		switch {
		case flag == "--count" || flag == "--host" || flag == "--scope":
			if !hasVal {
				if i+1 >= len(args) {
					return a.usage(fmt.Sprintf("sample: %s needs a value", flag))
				}
				i++
				val = args[i]
			}
			switch flag {
			case "--count":
				n, err := strconv.Atoi(val)
				if err != nil || n < 1 {
					return a.usage(fmt.Sprintf("sample: --count wants a whole number of at least 1, got %q", val))
				}
				req.Count = n
			case "--host":
				req.Host = val
			default:
				req.Scope = val
			}
		case isFlag(arg):
			return a.usage(fmt.Sprintf("sample: unknown flag %q", arg))
		case name != "":
			return a.usage(fmt.Sprintf("sample: unexpected argument %q", arg))
		default:
			name = arg
		}
	}
	if name == "" {
		return a.usage("sample: want a source name")
	}
	var src *int
	for i, s := range a.cfg.Sources {
		if s.Name == name {
			src = &i
			break
		}
	}
	if src == nil {
		return a.usage(fmt.Sprintf("unknown source %q", name))
	}
	s := a.cfg.Sources[*src]

	res, err := syncer.Sample(s, req)
	if err != nil {
		return a.fail(fmt.Errorf("sample %s: %w", name, err))
	}
	for _, f := range res.Failures {
		fmt.Fprintf(a.err, "hh: warning: %s\n", f)
	}
	if len(res.Hosts) == 0 {
		switch {
		case req.Host != "":
			fmt.Fprintf(a.err, "hh: sample %s: no Host named %q\n", name, req.Host)
		case len(res.Failures) > 0:
			fmt.Fprintf(a.err, "hh: sample %s: nothing fetched\n", name)
		default:
			fmt.Fprintf(a.err, "hh: sample %s: the Source returned no Hosts\n", name)
		}
		return ExitError
	}

	doc := sample.Doc{Source: name, Type: s.Type, SavedAt: a.now()}
	var views []any
	for _, h := range res.Hosts {
		doc.Hosts = append(doc.Hosts, h.Data)
		views = append(views, pathView(s.Type, h.Data))
	}
	path, err := sample.Save(samplesDir(), doc)
	if err != nil {
		return a.fail(err)
	}

	fmt.Fprintf(a.out, "Sampled %d %s of %s, saved to %s\n", len(res.Hosts), plural(len(res.Hosts), "Host"), name, path)
	style := sample.Dotted
	if s.Type == "gcp" {
		style = sample.Slashed
	}
	tw := tabwriter.NewWriter(a.out, 0, 4, 3, ' ', 0)
	fmt.Fprintln(tw, "PATH\tEXAMPLE")
	for _, l := range sample.Paths(views, style) {
		fmt.Fprintf(tw, "%s\t%s\n", l.Path, l.Example)
	}
	tw.Flush()
	return ExitOK
}

// pathView is the data a `fields` path addresses: for Chef the merged node,
// for the other Sources the response itself.
func pathView(sourceType string, data any) any {
	if n, ok := data.(map[string]any); ok && sourceType == "chef" {
		return chef.NodeView(n)
	}
	return data
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
