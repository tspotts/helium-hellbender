// Package modeltest builds stored rows for tests that need a Host with a
// known tile, without running the Template engine.
package modeltest

import (
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// LabelsGroup is the Row group LabelRows puts its rows in.
const LabelsGroup = "labels"

// AttrRows is one row per key of attrs, in alphabetical key order ignoring
// case.
func AttrRows(attrs map[string]model.Values) []model.Row {
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := strings.ToLower(keys[i]), strings.ToLower(keys[j])
		return a < b || a == b && keys[i] < keys[j]
	})
	rows := make([]model.Row, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, model.Row{Label: k, Values: attrs[k]})
	}
	return rows
}

// LabelRows is one row per key=value label (split at the first "=", or at
// the first ":" when there is no "="), all in the LabelsGroup Row group.
func LabelRows(labels ...string) []model.Row {
	rows := make([]model.Row, 0, len(labels))
	for _, l := range labels {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			k, v, _ = strings.Cut(l, ":")
		}
		rows = append(rows, model.Row{Label: k, Values: model.Values{v}, Group: LabelsGroup})
	}
	return rows
}

// LabelSources is one Source whose tile holds the labels as LabelRows, for a
// Host built by hand that needs a few key=value rows and nothing else.
func LabelSources(labels ...string) []model.Provenance {
	return []model.Provenance{{Source: "inv", SourceType: "inventory", Scope: "s", Rows: LabelRows(labels...)}}
}

// RowsOf is AttrRows followed by LabelRows.
func RowsOf(attrs map[string]model.Values, labels ...string) []model.Row {
	return append(AttrRows(attrs), LabelRows(labels...)...)
}

// GroupedRows is AttrRows without the keys, then one row for each of keys, in
// the order given, in the Row group named group.
func GroupedRows(attrs map[string]model.Values, group string, keys ...string) []model.Row {
	plain := map[string]model.Values{}
	for k, v := range attrs {
		plain[k] = v
	}
	for _, k := range keys {
		delete(plain, k)
	}
	rows := AttrRows(plain)
	for _, k := range keys {
		if v, ok := attrs[k]; ok {
			rows = append(rows, model.Row{Label: k, Values: v, Group: group})
		}
	}
	return rows
}
