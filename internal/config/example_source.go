package config

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// commentedOut matches the Example's convention for config that is commented
// out: "#" directly followed by a non-space ("# " starts prose).
var commentedOut = regexp.MustCompile(`(?m)^#(\S)`)

// ExampleSource is the Example config's entry for a Source type, with any
// commented-out lines of it in effect. It is how code and tests build a Source
// from the Example without writing Templates of their own.
func ExampleSource(typ string) (Source, bool) {
	for _, s := range ExampleSources() {
		if s.Type == typ {
			return s, true
		}
	}
	return Source{}, false
}

// ExampleSources are all the Example config's [[source]] entries, in file
// order, with the commented-out ones in effect. The file order is the Source
// order (ADR 0008).
func ExampleSources() []Source {
	var cfg Config
	if _, err := toml.Decode(commentedOut.ReplaceAllString(Example, "$1"), &cfg); err != nil {
		return nil
	}
	return cfg.Sources
}

// SourceTypes are the Source types the Example config has an entry for, in the
// order it shows them.
var SourceTypes = []string{"inventory", "gcp", "chef", "relbase"}

// optionalLines are Source keys the Example keeps commented out in an entry
// to append: they only narrow or tune a Source.
var optionalLines = regexp.MustCompile(`^#(stale_after|exclude_hosts)\b`)

// ExampleEntry is the Example config's first [[source]] entry of a Source type
// as text to append to a config: the comment that introduces it, its keys and
// its Templates, with the commented-out lines needed to make it work in
// effect. It is "" for a type the Example has no entry for.
func ExampleEntry(typ string) string {
	lines := strings.Split(Example, "\n")
	isHeader := func(l string) bool { return l == "[[source]]" || l == "#[[source]]" }
	start := -1
	for i, l := range lines {
		if !isHeader(l) {
			continue
		}
		for _, n := range lines[i+1 : min(i+4, len(lines))] {
			if strings.TrimPrefix(n, "#") == fmt.Sprintf("type = %q", typ) {
				start = i
			}
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 {
		return ""
	}
	// The comment block directly above the header introduces the entry.
	for start > 0 && strings.HasPrefix(lines[start-1], "#") && !isHeader(lines[start-1]) {
		start--
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if !isHeader(lines[i]) || i == start {
			continue
		}
		if strings.Contains(strings.Join(lines[start:i], "\n"), "type = ") {
			end = i
			for end > start && strings.HasPrefix(lines[end-1], "#") && !isHeader(lines[end-1]) {
				end--
			}
			break
		}
	}
	var out []string
	for _, l := range lines[start:end] {
		if !optionalLines.MatchString(l) {
			l = commentedOut.ReplaceAllString(l, "$1")
		}
		out = append(out, l)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

// ExampleTemplates is the Example's Template keys for a Source type as config
// text: host_name, keys, the [source.fields] table and the [[source.row]] tables. It goes at the end of a
// [[source]] entry, after its other keys. It is empty when the Example has none.
func ExampleTemplates(typ string) string {
	s, ok := ExampleSource(typ)
	if !ok {
		return ""
	}
	var b bytes.Buffer
	enc := toml.NewEncoder(&b)
	if s.HostName != "" {
		enc.Encode(map[string]string{"host_name": s.HostName}) //nolint:errcheck // a bytes.Buffer does not fail
	}
	if s.Keys != nil {
		enc.Encode(map[string][]string{"keys": *s.Keys}) //nolint:errcheck
	}
	switch f := s.Fields.(type) {
	case nil:
	case map[string]any: // chef: a table of result names to paths
		b.WriteString("[source.fields]\n")
		enc.Encode(f) //nolint:errcheck
	default: // gcp: a list
		enc.Encode(map[string]any{"fields": f}) //nolint:errcheck
	}
	for _, r := range s.Rows {
		b.WriteString("[[source.row]]\n")
		enc.Encode(r) //nolint:errcheck
	}
	return b.String()
}
