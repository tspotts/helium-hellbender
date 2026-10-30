package engine

import (
	"fmt"
	"strings"
	"text/template"
	"text/template/parse"
)

// Check renders every Template against each of hosts, the decoded responses of
// a Sample as the Templates see them, and returns the problems it finds: a
// host_name that is blank or repeated, a Template that fails for a Host, and a
// key or tile that is empty for every Host. Where an empty Template reads a
// path that is in no Host, the message adds the hint "likely typo". It also
// returns hints, which do not fail a check: each tile label that is empty for
// every Host, since a fact may be absent from a whole Sample. It ignores Sync
// state and never connects anywhere.
func (e *Engine) Check(hosts []any) (problems, hints []string) {
	cov := e.NewCoverage()
	named := map[string]int{} // host_name to the first Host (1-based) that has it
	var blank []int
	for i, h := range hosts {
		n := i + 1
		o, err := cov.Render(h)
		if err != nil {
			problems = append(problems, fmt.Sprintf("host %s: %v", hostLabel(n, e.HostName(h)), err))
			continue
		}
		switch first, dup := named[o.Name]; {
		case o.Name == "":
			blank = append(blank, n)
		case dup:
			problems = append(problems, fmt.Sprintf("host_name %q is rendered for hosts #%d and #%d; each Host needs its own name", o.Name, first, n))
		default:
			named[o.Name] = n
		}
	}
	// A blank host_name for every Host is one problem with the typo hint, not
	// one line per Host.
	if len(blank) > 0 && len(blank) == len(hosts) {
		problems = append(problems, "host_name renders blank for every sampled Host"+e.typoHint(e.hostName.tmpl, hosts))
	} else {
		for _, n := range blank {
			problems = append(problems, fmt.Sprintf("host #%d: host_name renders blank", n))
		}
	}
	for _, t := range cov.empties() {
		if t.name == "host_name" && len(blank) == len(hosts) {
			continue // reported above
		}
		problems = append(problems, t.name+" is empty for every sampled Host"+e.typoHint(t.tmpl, hosts))
	}
	for _, l := range cov.emptyLabels() {
		hints = append(hints, fmt.Sprintf("tile label %q is empty for every sampled Host", l))
	}
	return problems, hints
}

func hostLabel(n int, name string) string {
	if name == "" {
		return fmt.Sprintf("#%d", n)
	}
	return fmt.Sprintf("#%d (%s)", n, name)
}

// typoHint is "; likely typo: .a.b is in no sampled Host" for the paths of t
// that no Host has, or "" when every path is somewhere.
func (e *Engine) typoHint(t *template.Template, hosts []any) string {
	var missing []string
	for _, p := range rootPaths(t) {
		found := false
		for _, h := range hosts {
			if hasPath(h, p) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, "."+strings.Join(p, "."))
		}
	}
	switch len(missing) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf(" (likely typo: %s is in no sampled Host)", missing[0])
	}
	return fmt.Sprintf(" (likely typo: %s are in no sampled Host)", strings.Join(missing, ", "))
}

func hasPath(v any, path []string) bool {
	for _, el := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		v = m[el]
	}
	return v != nil
}

// rootPaths are the field paths a Template reads from ".", or from "$", in
// order and without repeats. Inside range and with a "." is another value, so
// paths read there are not followed.
func rootPaths(t *template.Template) [][]string {
	if t.Tree == nil || t.Root == nil {
		return nil
	}
	var out [][]string
	seen := map[string]bool{}
	add := func(p []string) {
		if k := strings.Join(p, "\x00"); len(p) > 0 && !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	var walk func(n parse.Node, inScope bool)
	walkPipe := func(p *parse.PipeNode, inScope bool) {
		if p == nil {
			return
		}
		for _, c := range p.Cmds {
			for _, a := range c.Args {
				walkArg(a, inScope, add)
			}
		}
	}
	walk = func(n parse.Node, rootScope bool) {
		switch t := n.(type) {
		case *parse.ListNode:
			if t == nil {
				return
			}
			for _, c := range t.Nodes {
				walk(c, rootScope)
			}
		case *parse.ActionNode:
			walkPipe(t.Pipe, rootScope)
		case *parse.IfNode:
			walkPipe(t.Pipe, rootScope)
			walk(t.List, rootScope)
			walk(t.ElseList, rootScope)
		case *parse.RangeNode:
			walkPipe(t.Pipe, rootScope)
			walk(t.List, false)
			walk(t.ElseList, rootScope)
		case *parse.WithNode:
			walkPipe(t.Pipe, rootScope)
			walk(t.List, false)
			walk(t.ElseList, rootScope)
		}
	}
	walk(t.Root, true)
	return out
}

// walkArg reports the root path an argument reads, if any.
func walkArg(a parse.Node, rootScope bool, add func([]string)) {
	switch t := a.(type) {
	case *parse.FieldNode:
		if rootScope {
			add(t.Ident)
		}
	case *parse.VariableNode:
		if len(t.Ident) > 1 && t.Ident[0] == "$" {
			add(t.Ident[1:])
		}
	case *parse.PipeNode:
		for _, c := range t.Cmds {
			for _, x := range c.Args {
				walkArg(x, rootScope, add)
			}
		}
	}
}
