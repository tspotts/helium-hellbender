package engine

import (
	"fmt"
	"math"
	"net/netip"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"unicode/utf8"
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
		// index, slice and len replace the builtins of the same names, which
		// fail on a missing value: here it stays missing (story 22).
		"index": safeIndex,
		"slice": safeSlice,
		"len":   safeLen,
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
		"upper":    func(v any) string { return strings.ToUpper(text(v)) },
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
		// values is each entry's value, in the order of keys.
		"values": func(v any) list {
			m, _ := v.(map[string]any)
			var out []string
			for _, k := range sortedKeys(m) {
				out = append(out, text(m[k]))
			}
			return toList(out)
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
		// sort_num orders numbers by value, then whatever is not a number as
		// sort does.
		"sort_num": func(v any) list {
			s := append([]string(nil), items(v)...)
			sort.SliceStable(s, func(i, j int) bool {
				a, aok := strconv.ParseFloat(strings.TrimSpace(s[i]), 64)
				b, bok := strconv.ParseFloat(strings.TrimSpace(s[j]), 64)
				switch {
				case aok == nil && bok == nil && a != b:
					return a < b
				case aok == nil && bok != nil:
					return true
				case aok != nil && bok == nil:
					return false
				}
				x, y := strings.ToLower(s[i]), strings.ToLower(s[j])
				return x < y || x == y && s[i] < s[j]
			})
			return toList(s)
		},
		"reverse": func(v any) list {
			s := items(v)
			out := make([]string, len(s))
			for i, e := range s {
				out[len(s)-1-i] = e
			}
			return toList(out)
		},
		"first": func(v any) string {
			if s := items(v); len(s) > 0 {
				return s[0]
			}
			return ""
		},
		"last": func(v any) string {
			if s := items(v); len(s) > 0 {
				return s[len(s)-1]
			}
			return ""
		},
		"join": func(sep string, v any) string { return strings.Join(items(v), sep) },
		"split": func(sep string, v any) list {
			s := text(v)
			if s == "" {
				return nil
			}
			return toList(strings.Split(s, sep))
		},
		"trim_prefix": func(prefix string, v any) string { return strings.TrimPrefix(text(v), prefix) },
		"trim_suffix": func(suffix string, v any) string { return strings.TrimSuffix(text(v), suffix) },
		"replace":     func(old, repl string, v any) string { return strings.ReplaceAll(text(v), old, repl) },
		"contains":    func(sub string, v any) bool { return strings.Contains(text(v), sub) },
		"has_prefix":  func(prefix string, v any) bool { return strings.HasPrefix(text(v), prefix) },
		"has_suffix":  func(suffix string, v any) bool { return strings.HasSuffix(text(v), suffix) },
		// match is an unanchored, case-sensitive RE2 search, the dialect of
		// exclude_hosts. A pattern that does not compile is a config mistake,
		// so it is an error and not a missing value.
		"match": func(pattern string, v any) (bool, error) {
			re, err := compileOnce(pattern)
			if err != nil {
				return false, fmt.Errorf("match: %w", err)
			}
			return re.MatchString(text(v)), nil
		},
		// int reads a number or numeric text; anything else is 0.
		"int": func(v any) int {
			s := strings.TrimSpace(text(v))
			if n, err := strconv.Atoi(s); err == nil {
				return n
			}
			if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				return int(f)
			}
			return 0
		},
		// short_name is the first label of a dotted name, so web1 from
		// web1.corp.example.com. An IP address is not cut.
		"short_name": func(v any) string {
			s := strings.TrimRight(strings.TrimSpace(text(v)), ".")
			if _, err := netip.ParseAddr(strings.Trim(s, "[]")); err == nil {
				return s
			}
			name, _, _ := strings.Cut(s, ".")
			return name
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

var regexps sync.Map // pattern -> *regexp.Regexp

func compileOnce(pattern string) (*regexp.Regexp, error) {
	if re, ok := regexps.Load(pattern); ok {
		return re.(*regexp.Regexp), nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	regexps.Store(pattern, re)
	return re, nil
}

// safeIndex is index that reads a missing value, an absent key or an
// out-of-range position as missing (nil) instead of failing.
func safeIndex(item any, idx ...any) any {
	cur := item
	for _, i := range idx {
		if cur == nil {
			return nil
		}
		v := reflect.ValueOf(cur)
		switch v.Kind() {
		case reflect.Map:
			k := reflect.ValueOf(i)
			if !k.IsValid() || !k.Type().AssignableTo(v.Type().Key()) {
				if !k.IsValid() || !k.Type().ConvertibleTo(v.Type().Key()) {
					return nil
				}
				k = k.Convert(v.Type().Key())
			}
			e := v.MapIndex(k)
			if !e.IsValid() {
				return nil
			}
			cur = e.Interface()
		case reflect.String:
			// A position in text is a character, not a byte.
			r := []rune(v.String())
			n, ok := asInt(i)
			if !ok || n < 0 || n >= len(r) {
				return nil
			}
			cur = string(r[n])
		case reflect.Slice, reflect.Array:
			n, ok := asInt(i)
			if !ok || n < 0 || n >= v.Len() {
				return nil
			}
			cur = v.Index(n).Interface()
		default:
			return nil
		}
	}
	return cur
}

// safeSlice is slice that reads a missing value or an out-of-range bound as
// missing (nil) instead of failing.
func safeSlice(item any, idx ...any) any {
	if item == nil || len(idx) > 2 {
		return nil
	}
	v := reflect.ValueOf(item)
	var runes []rune
	size := 0
	switch v.Kind() {
	case reflect.Slice:
		size = v.Len()
	case reflect.String:
		// Bounds in text are characters, so a slice never cuts one in half.
		runes = []rune(v.String())
		size = len(runes)
	default:
		return nil
	}
	lo, hi := 0, size
	if len(idx) > 0 {
		n, ok := asInt(idx[0])
		if !ok {
			return nil
		}
		lo = n
	}
	if len(idx) > 1 {
		n, ok := asInt(idx[1])
		if !ok {
			return nil
		}
		hi = n
	}
	if lo < 0 || hi < lo || hi > size {
		return nil
	}
	if v.Kind() == reflect.String {
		return string(runes[lo:hi])
	}
	return v.Slice(lo, hi).Interface()
}

// safeLen is len that reads a missing value as empty.
func safeLen(item any) int {
	if item == nil {
		return 0
	}
	switch v := reflect.ValueOf(item); v.Kind() {
	case reflect.String:
		return utf8.RuneCountInString(v.String())
	case reflect.Map, reflect.Slice, reflect.Array:
		return v.Len()
	}
	return 0
}

func asInt(v any) (int, bool) {
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(r.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(r.Uint()), true
	}
	return 0, false
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
