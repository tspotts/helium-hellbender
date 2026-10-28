package gcp

import "strings"

// Project applies Request fields to one decoded instance, as the API's
// `fields` mask would: only the selected parts are kept. It is how `hh config
// check` sees an instance of a Sample (which holds whole instances) the way a
// Sync with those fields would. Selectors are Google's syntax: `a/b`,
// `a(b,c/d)`, `*`.
func Project(instance any, fields []string) any {
	if len(fields) == 0 {
		return instance
	}
	root := &mask{kids: map[string]*mask{}}
	for _, f := range fields {
		for _, sel := range splitTop(f, ',') {
			root.add(sel)
		}
	}
	return root.apply(instance)
}

// mask is a tree of selected keys; no children means everything below is kept.
type mask struct{ kids map[string]*mask }

func (m *mask) add(sel string) {
	sel = strings.TrimSpace(sel)
	if sel == "" {
		return
	}
	head, rest, _ := cutTop(sel, '/')
	name, sub, hasSub := strings.Cut(head, "(")
	name = strings.TrimSpace(name)
	kid := m.kids[name]
	if kid == nil {
		kid = &mask{kids: map[string]*mask{}}
		m.kids[name] = kid
	}
	switch {
	case hasSub:
		for _, s := range splitTop(strings.TrimSuffix(sub, ")"), ',') {
			kid.add(s)
		}
	case rest != "":
		kid.add(rest)
	}
}

func (m *mask) apply(v any) any {
	if len(m.kids) == 0 {
		return v
	}
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, sub := range m.kids {
			if k == "*" {
				for ek, ev := range t {
					out[ek] = sub.apply(ev)
				}
				continue
			}
			if ev, ok := t[k]; ok {
				out[k] = sub.apply(ev)
			}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = m.apply(e)
		}
		return out
	}
	return v
}

// splitTop splits s at sep outside parentheses.
func splitTop(s string, sep byte) []string {
	var out []string
	for s != "" {
		head, rest, found := cutTop(s, sep)
		out = append(out, head)
		if !found {
			break
		}
		s = rest
	}
	return out
}

func cutTop(s string, sep byte) (head, rest string, found bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				return s[:i], s[i+1:], true
			}
		}
	}
	return s, "", false
}
