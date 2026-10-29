// Package engine renders a Source's Templates against one decoded API response
// and returns the Observation they describe (spec #331, ADR 0006). It is the
// part every Source type shares once its transport has produced a response:
// the Source supplies the decoded data for one Host and the Templates from its
// config entry; the engine knows nothing of GCP, Chef, Relbase or inventory.
package engine

import (
	"fmt"
	"strings"
	"sync"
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
	// capture, when set, makes Render keep the data it is given instead of
	// rendering Observations (see Capturing).
	capture *Capture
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
// and returns its Observation with Name, Keys, Addresses, Rows
// set. Null and missing values render empty. A Template that fails to execute
// returns an error naming it.
func (e *Engine) Render(data any) (model.Observation, error) {
	return e.render(data, nil)
}

func (e *Engine) render(data any, cov *Coverage) (model.Observation, error) {
	if e.capture != nil {
		name := e.HostName(data)
		e.capture.add(name, data)
		return model.Observation{Name: name}, nil
	}
	data = wrap(data)
	name, err := e.hostName.run(data, "")
	if err != nil {
		return model.Observation{}, err
	}
	o := model.Observation{Name: firstLine(name)}
	cov.note("host_name", o.Name != "")

	seen := map[string]bool{}
	for ki, k := range e.keys {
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
		cov.note(fmt.Sprintf("keys[%d]", ki), len(lines(out)) > 0)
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
		cov.note(fmt.Sprintf("row#%d", i), len(vals) > 0)
		if e.labels[i] == nil {
			for _, line := range vals {
				k, v, ok := strings.Cut(line, "=")
				if k = strings.TrimSpace(k); !ok || k == "" {
					continue // no key to label a row with: dropped, like an empty label
				}
				o.Rows = append(o.Rows, model.Row{Label: k, Values: model.Values{strings.TrimSpace(v)}, Group: spec.Group})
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

// rowName names row i in a warning: its label when that is literal text, else
// its position.
func (e *Engine) rowName(i int) string {
	if l := e.labels[i]; l != nil {
		if t := strings.TrimSpace(l.text); t != "" && !strings.Contains(t, "{{") {
			return fmt.Sprintf("row %q", t)
		}
	}
	return fmt.Sprintf("row #%d", i+1)
}

// Coverage renders the Hosts of one Scope through an Engine and remembers
// which Templates produced something. A Template that rendered empty for every
// Host is almost certainly a mistake (a typo in a path), so Warnings lists it.
// Rows marked optional are left out, since a fact may legitimately be absent
// for a whole Scope; host_name and keys cannot be optional.
type Coverage struct {
	e      *Engine
	hosts  int
	filled map[string]bool
}

// NewCoverage starts a Scope's tally.
func (e *Engine) NewCoverage() *Coverage {
	return &Coverage{e: e, filled: map[string]bool{}}
}

// Render is Engine.Render that also records what data filled.
func (c *Coverage) Render(data any) (model.Observation, error) {
	o, err := c.e.render(data, c)
	if err == nil {
		c.hosts++
	}
	return o, err
}

func (c *Coverage) note(template string, filled bool) {
	if c != nil && filled {
		c.filled[template] = true
	}
}

// Warnings is one message per Template that was empty for every Host rendered,
// in config order. A Scope with no Host has none.
func (c *Coverage) Warnings() []string {
	var out []string
	for _, t := range c.empties() {
		out = append(out, t.name+" matched nothing for any host")
	}
	return out
}

// emptyTemplate is a Template that rendered empty for every Host.
type emptyTemplate struct {
	name string
	tmpl *template.Template
}

// empties lists the Templates that were empty for every Host rendered, in
// config order, leaving out optional rows.
func (c *Coverage) empties() []emptyTemplate {
	if c.hosts == 0 {
		return nil
	}
	var out []emptyTemplate
	warn := func(key, name string, t *template.Template) {
		if !c.filled[key] {
			out = append(out, emptyTemplate{name, t})
		}
	}
	warn("host_name", "host_name", c.e.hostName.tmpl)
	for i, k := range c.e.keys {
		key := fmt.Sprintf("keys[%d]", i)
		warn(key, key, k.tmpl)
	}
	for i, r := range c.e.rows {
		if !r.Optional {
			warn(fmt.Sprintf("row#%d", i), c.e.rowName(i), c.e.values[i].tmpl)
		}
	}
	return out
}

// HostName is the name host_name renders for data, or "" when it renders empty
// or fails. It never reports an error: a Sample must be savable while the
// Templates are still being written.
func (e *Engine) HostName(data any) string {
	name, err := e.hostName.run(wrap(data), "")
	if err != nil {
		return ""
	}
	return firstLine(name)
}

// Captured is one Host's decoded response and the name host_name gave it.
type Captured struct {
	Name string
	Data any
}

// Capture collects the data a capturing Engine was given, for `hh sample`.
type Capture struct {
	mu    sync.Mutex
	hosts []Captured
}

func (c *Capture) add(name string, data any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hosts = append(c.hosts, Captured{Name: name, Data: data})
}

// Hosts is what was captured, in arrival order.
func (c *Capture) Hosts() []Captured {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Captured(nil), c.hosts...)
}

// Capturing returns a copy of e whose Render renders nothing: it records each
// Host's decoded response, so a Source's own fetch can be run without turning
// the responses into Observations. Each Observation it returns carries only
// the Host name.
func (e *Engine) Capturing() (*Engine, *Capture) {
	c := &Capture{}
	cp := *e
	cp.capture = c
	return &cp, c
}
