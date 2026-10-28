// Package engine renders a Source's Templates against one decoded API response
// and returns the Observation they describe (spec #331, ADR 0006). It is the
// part every Source type shares once its transport has produced a response:
// the Source supplies the decoded data for one Host and the Templates from its
// config entry; the engine knows nothing of GCP, Chef, Relbase or inventory.
package engine

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Spec is the Templates of one [[source]] entry.
type Spec struct {
	HostName string
	Keys     []string
	Rows     []RowSpec
}

// RowSpec is one [[source.row]]. A nil Label expands the row: each line of its
// value is a key=value pair and becomes a Tile row labelled with the key.
type RowSpec struct {
	Label    *string
	Value    string
	Group    string
	Optional bool
}

type compiled struct {
	text string
	tmpl *template.Template
	// usesName is set when the Template calls host_name, so each Render must
	// bind the name just rendered.
	usesName bool
}

// Engine is a Spec compiled. It is safe for concurrent use.
type Engine struct {
	hostName compiled
	keys     []compiled
	labels   []*compiled // nil entry: the row has no label
	values   []compiled
	rows     []RowSpec
}

// New parses every Template. A syntax error or a call to an unknown function is
// returned, naming the Template.
func New(spec Spec) (*Engine, error) {
	e := &Engine{rows: spec.Rows}
	var err error
	if e.hostName, err = compile("host_name", spec.HostName); err != nil {
		return nil, err
	}
	for i, k := range spec.Keys {
		c, err := compile(fmt.Sprintf("keys[%d]", i), k)
		if err != nil {
			return nil, err
		}
		e.keys = append(e.keys, c)
	}
	for i, r := range spec.Rows {
		var lab *compiled
		if r.Label != nil {
			c, err := compile(fmt.Sprintf("row[%d] label", i), *r.Label)
			if err != nil {
				return nil, err
			}
			lab = &c
		}
		v, err := compile(fmt.Sprintf("row[%d] value", i), r.Value)
		if err != nil {
			return nil, err
		}
		e.labels = append(e.labels, lab)
		e.values = append(e.values, v)
	}
	return e, nil
}

func compile(name, text string) (compiled, error) {
	t, err := template.New(name).Funcs(funcs("")).Option("missingkey=zero").Parse(text)
	if err != nil {
		return compiled{}, fmt.Errorf("%s: %w", name, err)
	}
	return compiled{text: text, tmpl: t, usesName: strings.Contains(text, "host_name")}, nil
}

// Render runs the Templates against data, the decoded response for one Host,
// and returns its Observation with Name, Keys, Addresses, Rows and Templated
// set. Null and missing values render empty. A Template that fails to execute
// returns an error naming it.
func (e *Engine) Render(data any) (model.Observation, error) {
	data = wrap(data)
	name, err := e.hostName.run(data, "")
	if err != nil {
		return model.Observation{}, err
	}
	o := model.Observation{Templated: true, Name: firstLine(name)}

	seen := map[string]bool{}
	for _, k := range e.keys {
		out, err := k.run(data, o.Name)
		if err != nil {
			return model.Observation{}, err
		}
		for _, v := range lines(out) {
			v = normKey(v)
			if v == "" || seen[v] {
				continue
			}
			seen[v] = true
			o.Keys = append(o.Keys, v)
			if a, ok := model.AddressOfKey(v); ok {
				o.Addresses = append(o.Addresses, a)
			}
		}
	}

	for i, spec := range e.rows {
		label := ""
		if l := e.labels[i]; l != nil {
			out, err := l.run(data, o.Name)
			if err != nil {
				return model.Observation{}, err
			}
			if label = firstLine(out); label == "" {
				continue // a label that renders empty drops the row
			}
		}
		out, err := e.values[i].run(data, o.Name)
		if err != nil {
			return model.Observation{}, err
		}
		vals := lines(out)
		if e.labels[i] == nil {
			for _, line := range vals {
				k, v, _ := strings.Cut(line, "=")
				o.Rows = append(o.Rows, model.Row{Label: strings.TrimSpace(k), Values: model.Values{strings.TrimSpace(v)}, Group: spec.Group})
			}
			continue
		}
		if len(vals) > 0 {
			o.Rows = append(o.Rows, model.Row{Label: label, Values: model.Values(vals), Group: spec.Group})
		}
	}
	return o, nil
}

// run executes one Template. name is the host name the host_name function
// returns.
func (c compiled) run(data any, name string) (string, error) {
	t := c.tmpl
	if c.usesName {
		cl, err := t.Clone()
		if err != nil {
			return "", err
		}
		t = cl.Funcs(funcs(name))
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		// A path read through a null or an absent value (.sa.email where sa is
		// null) is a missing value, and a missing value renders empty.
		if strings.Contains(err.Error(), "nil pointer evaluating") {
			return "", nil
		}
		return "", fmt.Errorf("%s: %w", c.tmpl.Name(), err)
	}
	return strings.ReplaceAll(b.String(), "<no value>", ""), nil
}

// lines is the list rule: one value per line, each trimmed, empties dropped.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func firstLine(s string) string {
	if l := lines(s); len(l) > 0 {
		return l[0]
	}
	return ""
}

// normKey is a Merge key as it is stored: trimmed, lower case, with no
// trailing dot.
func normKey(s string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(s)), ".")
}
