package config

import (
	"bytes"
	"regexp"

	"github.com/BurntSushi/toml"
)

// commentedOut matches the Example's convention for config that is commented
// out: "#" directly followed by a non-space ("# " starts prose).
var commentedOut = regexp.MustCompile(`(?m)^#(\S)`)

// ExampleSource is the Example config's entry for a Source type, with any
// commented-out lines of it in effect. It is how code and tests build a Source
// from the Example without writing Templates of their own.
func ExampleSource(typ string) (Source, bool) {
	var cfg Config
	if _, err := toml.Decode(commentedOut.ReplaceAllString(Example, "$1"), &cfg); err != nil {
		return Source{}, false
	}
	for _, s := range cfg.Sources {
		if s.Type == typ {
			return s, true
		}
	}
	return Source{}, false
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
