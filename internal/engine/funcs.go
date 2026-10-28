package engine

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"text/template"
)

// list is a list-valued result. It prints one value per line, which is how a
// Template yields several values (the list rule).
type list []any

func (l list) String() string {
	parts := make([]string, len(l))
	for i, v := range l {
		parts[i] = fmt.Sprint(v)
	}
	return strings.Join(parts, "\n")
}

// wrap makes decoded data presentable to Templates: lists become list, so
// printing one gives a value per line.
func wrap(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = wrap(e)
		}
		return out
	case []any:
		out := make(list, len(x))
		for i, e := range x {
			out[i] = wrap(e)
		}
		return out
	case []string:
		out := make(list, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out
	}
	return v
}

// text is how every function reads its argument: a missing value (nil) is the
// empty string, never an error.
func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// items reads a function's list argument: a list, a Go slice, or nothing.
func items(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case list:
		out := make([]string, len(x))
		for i, e := range x {
			out[i] = text(e)
		}
		return out
	case []string:
		return x
	case []any:
		out := make([]string, len(x))
		for i, e := range x {
			out[i] = text(e)
		}
		return out
	}
	return []string{text(v)}
}

func toList(s []string) list {
	out := make(list, len(s))
	for i, e := range s {
		out[i] = e
	}
	return out
}

// funcs is the function set: the standard text/template builtins plus ours.
// Every function accepts a missing value. name is what host_name returns.
func funcs(name string) template.FuncMap {
	return template.FuncMap{
		"host_name": func() string { return name },
		// qualified is the value lower-cased, trimmed and without a trailing
		// dot when it is a dotted name or an IP address, and empty otherwise:
		// a short name such as web1 could be anyone's, so it links nothing.
		"qualified": func(v any) string {
			s := strings.TrimRight(strings.ToLower(strings.TrimSpace(text(v))), ".")
			if _, err := netip.ParseAddr(strings.Trim(s, "[]")); err == nil || strings.Contains(s, ".") {
				return s
			}
			return ""
		},
		"lower":    func(v any) string { return strings.ToLower(text(v)) },
		"basename": func(v any) string { s := text(v); return s[strings.LastIndex(s, "/")+1:] },
		// project_of is the ID after "projects/" in a GCP resource URL.
		"project_of": func(v any) string {
			_, rest, _ := strings.Cut(text(v), "/projects/")
			id, _, _ := strings.Cut(rest, "/")
			return id
		},
		// pluck is the key's value from each map in a map of maps.
		"pluck": func(key string, v any) list {
			m, _ := v.(map[string]any)
			var out []string
			for _, k := range sortedKeys(m) {
				if mm, ok := m[k].(map[string]any); ok && mm[key] != nil {
					out = append(out, text(mm[key]))
				}
			}
			return toList(out)
		},
		"keys": func(v any) list {
			m, _ := v.(map[string]any)
			return toList(sortedKeys(m))
		},
		// sort orders case-insensitively, byte order breaking ties.
		"sort": func(v any) list {
			s := append([]string(nil), items(v)...)
			sort.SliceStable(s, func(i, j int) bool {
				a, b := strings.ToLower(s[i]), strings.ToLower(s[j])
				return a < b || a == b && s[i] < s[j]
			})
			return toList(s)
		},
		"uniq": func(v any) list {
			var out []string
			seen := map[string]bool{}
			for _, s := range items(v) {
				if !seen[s] {
					seen[s] = true
					out = append(out, s)
				}
			}
			return toList(out)
		},
	}
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
