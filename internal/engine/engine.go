// Package engine renders a Source's Templates against one decoded API response
// and returns the Observation they describe (spec #331, ADR 0006). It is the
// part every Source type shares once its transport has produced a response:
// the Source supplies the decoded data for one Host and the Templates from its
// config entry; the engine knows nothing of GCP, Chef, Relbase or inventory.
package engine

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"text/template"
	"text/template/parse"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Spec is the Templates of one [[source]] entry.
type Spec struct {
	HostName string
	Keys     []string
	// Tile renders to the text of the Source tile: see parseTile.
	Tile string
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
	tile     compiled
	// capture, when set, makes Render keep the data it is given instead of
	// rendering Observations (see Capturing).
	capture *Capture
}

// New parses every Template. A syntax error or a call to an unknown function is
// returned, naming the Template.
func New(spec Spec) (*Engine, error) {
	e := &Engine{}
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
	if e.tile, err = compile("tile", spec.Tile); err != nil {
		return nil, err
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

	out, err := e.tile.run(data, o.Name)
	if err != nil {
		return model.Observation{}, err
	}
	rows, empty := parseTile(out)
	o.Rows = rows
	cov.noteTile(rows, empty)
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
		if isNilPointer(err) {
			return c.runByNode(t, data)
		}
		return "", fmt.Errorf("%s: %w", c.tmpl.Name(), err)
	}
	return strings.ReplaceAll(b.String(), "<no value>", ""), nil
}

func isNilPointer(err error) bool {
	return strings.Contains(err.Error(), "nil pointer evaluating")
}

// runByNode renders t one top-level node at a time, so a missing value empties
// only the node that read it ({{ .sa.email }} on its line) and not the rest of
// a tile. A node that reads through a missing value inside a range or an if
// renders empty as a whole, and so does one that reads a variable declared in
// an earlier node, which it cannot see. run only falls back to this after a
// missing value made the whole run fail.
func (c compiled) runByNode(t *template.Template, data any) (string, error) {
	var out strings.Builder
	for _, n := range t.Root.Nodes {
		part, err := t.Clone()
		if err != nil {
			return "", err
		}
		part.Tree = &parse.Tree{Name: t.Name(), ParseName: t.Name(), Root: &parse.ListNode{NodeType: parse.NodeList, Nodes: []parse.Node{n}}}
		var b strings.Builder
		if err := part.Execute(&b, data); err != nil {
			// The whole run already failed on a missing value, so a node that
			// cannot run on its own (it reads a variable an earlier node
			// declared) renders empty rather than turning the null into an error.
			continue
		}
		out.WriteString(b.String())
	}
	return strings.ReplaceAll(out.String(), "<no value>", ""), nil
}

// parseTile reads the text a tile Template rendered into Tile rows, and the
// labels of the lines that had a label but no value. Each line is trimmed and
// blank lines are dropped. A line splits at its first "=" into label and
// value, both trimmed; a line with no "=", an empty label or an empty value
// gives no row. A line of the form "[heading]" with no "=" opens a Row group:
// the rows after it belong to it until the next heading, so a heading with no
// rows leaves no trace. The same label on several lines is one row with
// several values, in order of first occurrence.
func parseTile(text string) (rows []model.Row, empty []string) {
	group := ""
	at := map[[2]string]int{} // group and label to the index of the row in rows
	for _, line := range lines(text) {
		label, value, ok := strings.Cut(line, "=")
		if !ok {
			if h, isHeading := strings.CutPrefix(line, "["); isHeading && strings.HasSuffix(h, "]") {
				if h = strings.TrimSpace(strings.TrimSuffix(h, "]")); h != "" {
					group = h
				}
			}
			continue
		}
		label, value = strings.TrimSpace(label), strings.TrimSpace(value)
		switch {
		case label == "":
		case value == "":
			empty = append(empty, label)
		default:
			k := [2]string{group, label}
			if i, seen := at[k]; seen {
				rows[i].Values = append(rows[i].Values, value)
				continue
			}
			at[k] = len(rows)
			rows = append(rows, model.Row{Label: label, Values: model.Values{value}, Group: group})
		}
	}
	return rows, empty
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

// Coverage renders the Hosts of one Scope through an Engine and remembers
// which Templates produced something. A Template that rendered empty for every
// Host is almost certainly a mistake (a typo in a path), so Warnings lists it.
// The tile is one Template, so it is judged as a whole: a single label that is
// empty for every Host may be a fact the Scope does not have, and is only
// reported as a hint by Check.
type Coverage struct {
	e      *Engine
	hosts  int
	filled map[string]bool
	// labels lists the labels a tile line gave, in order of first sight, and
	// labelFilled the ones that had a value for some Host.
	labels      []string
	labelFilled map[string]bool
}

// NewCoverage starts a Scope's tally.
func (e *Engine) NewCoverage() *Coverage {
	return &Coverage{e: e, filled: map[string]bool{}, labelFilled: map[string]bool{}}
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

// noteTile records one Host's tile: rows are what it rendered and empty the
// labels whose lines had no value.
func (c *Coverage) noteTile(rows []model.Row, empty []string) {
	if c == nil {
		return
	}
	c.note("tile", len(rows) > 0)
	for _, l := range empty {
		c.seeLabel(l)
	}
	for _, r := range rows {
		c.seeLabel(r.Label)
		c.labelFilled[r.Label] = true
	}
}

func (c *Coverage) seeLabel(label string) {
	if !slices.Contains(c.labels, label) {
		c.labels = append(c.labels, label)
	}
}

// emptyLabels lists the labels that some tile line named but that had no value
// for any Host, in order of first sight. Nothing is listed when the whole tile
// was empty, which empties reports instead.
func (c *Coverage) emptyLabels() []string {
	if c.hosts == 0 || !c.filled["tile"] {
		return nil
	}
	var out []string
	for _, l := range c.labels {
		if !c.labelFilled[l] {
			out = append(out, l)
		}
	}
	return out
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
// config order. A blank tile is a choice, not a mistake, so it is left out.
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
	if strings.TrimSpace(c.e.tile.text) != "" {
		warn("tile", "tile", c.e.tile.tmpl)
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
