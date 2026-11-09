// Package sample stores and describes a Sample: the raw responses `hh sample`
// saved for a few Hosts of one Source entry (see GLOSSARY.md). A Sample is
// private, unsanitized data, so it is written with mode 0600 and lives outside
// the Cache.
package sample

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/jsonx"
)

// Doc is a saved Sample.
type Doc struct {
	Source  string    `json:"source"`
	Type    string    `json:"type"`
	SavedAt time.Time `json:"saved_at"`
	// Hosts are the decoded responses, one per Host, as the Source's transport
	// returned them (Chef: whole nodes).
	Hosts []any `json:"hosts"`
}

// ErrNoSample means no Sample has been saved for the Source.
var ErrNoSample = errors.New("no Sample")

// Load reads the Sample of the named Source from dir. Numbers keep their
// written digits, as Templates see them. A Source with no Sample gives
// ErrNoSample.
func Load(dir, source string) (Doc, error) {
	f, err := os.Open(Path(dir, source))
	if errors.Is(err, os.ErrNotExist) {
		return Doc{}, ErrNoSample
	}
	if err != nil {
		return Doc{}, err
	}
	defer f.Close()
	var doc Doc
	if err := jsonx.UnmarshalRead(f, &doc); err != nil {
		return Doc{}, fmt.Errorf("read Sample of %s: %w", source, err)
	}
	return doc, nil
}

// Path is where the Sample of the named Source lives under dir.
func Path(dir, source string) string {
	return filepath.Join(dir, url.PathEscape(source)+".json")
}

// Save writes doc to Path(dir, doc.Source), replacing an earlier Sample. The
// directory is private to the user and the file is mode 0600.
func Save(dir string, doc Doc) (string, error) {
	b, err := json.Marshal(doc, jsontext.WithIndent("  "), json.FormatNilSliceAsNull(true))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// CreateTemp makes the file 0600, so it is never readable by others, even
	// briefly.
	tmp, err := os.CreateTemp(dir, ".sample-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	path := Path(dir, doc.Source)
	return path, os.Rename(tmp.Name(), path)
}

// Style is the path syntax a Source type's `fields` takes.
type Style int

const (
	// Dotted is Chef's syntax and the accessor path elsewhere: `a.b.c`, or an
	// array `["a","b.c"]` when an element contains a dot. A list is a value.
	Dotted Style = iota
	// Slashed is the GCP fields syntax: `a/b/c`, which reads through lists.
	Slashed
)

// Line is one path of a Sample with an example value.
type Line struct {
	Path    string
	Example string
}

// Paths lists every path found in hosts, sorted, each with the example from
// the first Host that has it.
func Paths(hosts []any, style Style) []Line {
	found := map[string]Line{}
	for _, h := range hosts {
		walk(nil, h, style, found)
	}
	out := make([]Line, 0, len(found))
	for _, l := range found {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func walk(path []string, v any, style Style, found map[string]Line) {
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 && len(path) > 0 {
			add(path, "{}", style, found)
			return
		}
		for k, c := range t {
			walk(append(path[:len(path):len(path)], k), c, style, found)
		}
	case []any:
		if style == Slashed && hasMap(t) {
			for _, c := range t {
				if _, ok := c.(map[string]any); ok {
					walk(path, c, style, found)
				}
			}
			return
		}
		add(path, compact(t), style, found)
	default:
		add(path, scalar(v), style, found)
	}
}

func hasMap(l []any) bool {
	for _, c := range l {
		if _, ok := c.(map[string]any); ok {
			return true
		}
	}
	return false
}

func add(path []string, example string, style Style, found map[string]Line) {
	if len(path) == 0 {
		return
	}
	p, ok := syntax(path, style)
	if !ok {
		return
	}
	if _, ok := found[p]; !ok {
		found[p] = Line{Path: p, Example: truncate(example)}
	}
}

// syntax writes path the way `fields` takes it. A path through a key that
// contains "." cannot be written in the dotted style, so it is left out.
func syntax(path []string, style Style) (string, bool) {
	if style == Slashed {
		return strings.Join(path, "/"), true
	}
	for _, el := range path {
		if strings.Contains(el, ".") || el == "" {
			return "", false
		}
	}
	return strings.Join(path, "."), true
}

func scalar(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case jsonx.Number:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}

func compact(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

const maxExample = 60

// truncate keeps an example on one short line.
func truncate(s string) string {
	s = strings.NewReplacer("\n", " ", "\t", " ").Replace(s)
	if utf8.RuneCountInString(s) <= maxExample {
		return s
	}
	r := []rune(s)
	return string(r[:maxExample-1]) + "…"
}
