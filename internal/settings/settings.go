// Package settings owns the Picker's enum settings: each setting's type, its
// config names, its default, how a name is parsed and how a bad name is
// reported. It knows nothing of the terminal; config validates through it and
// the Picker takes the resolved PickerOptions.
package settings

import (
	"fmt"
	"strings"
)

// PickerOptions are the resolved enum settings the Picker is built with. The
// zero value is every setting's default.
type PickerOptions struct {
	Layout       Layout
	TileFlow     TileFlow
	Highlight    Highlight
	EmptyChoices EmptyChoices

	SelectionStyle SelectionStyle
}

// Change is one Setting to write to the config file: Key is the config key and
// Value its TOML literal (`"stacked"`, `true`).
type Change struct {
	Key, Value string
}

// wantList joins names as "a, b or c" for an error message.
func wantList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// unknown is the standard error for a name no value of an enum setting has:
// `key: unknown noun "x" (want a, b or c)`.
func unknown(key, noun, name string, names []string) error {
	return fmt.Errorf("%s: unknown %s %q (want %s)", key, noun, name, wantList(names))
}

// Layout is how the Picker arranges the Host list and the Host detail.
type Layout int

const (
	// LayoutStacked puts the Host detail below the Host list.
	LayoutStacked Layout = iota
	// LayoutSideBySide puts the Host detail in a pane right of the Host list,
	// at any terminal width.
	LayoutSideBySide
	// LayoutAuto is LayoutSideBySide when the terminal is at least the Picker's
	// side-by-side minimum width and LayoutStacked when narrower, decided on
	// every frame.
	LayoutAuto

	// layoutCount ends the list; it is not a Layout.
	layoutCount
)

// DefaultLayout is the Layout when picker_layout is not set.
const DefaultLayout = LayoutStacked

// layoutNames are the picker_layout names, indexed by Layout.
var layoutNames = [layoutCount]string{
	LayoutStacked:    "stacked",
	LayoutSideBySide: "side-by-side",
	LayoutAuto:       "auto",
}

// String is the Layout's picker_layout name; empty for a value that is not a Layout.
func (l Layout) String() string {
	if l < 0 || l >= layoutCount {
		return ""
	}
	return layoutNames[l]
}

// LayoutNames are the valid picker_layout values, in docs order.
func LayoutNames() []string {
	return append([]string(nil), layoutNames[:]...)
}

// ParseLayout resolves a picker_layout name.
func ParseLayout(name string) (Layout, error) {
	for l, n := range layoutNames {
		if n == name {
			return Layout(l), nil
		}
	}
	return DefaultLayout, unknown("picker_layout", "layout", name, layoutNames[:])
}

// TileFlow is how the Host detail arranges Source tiles.
type TileFlow int

const (
	// TileFlowStrips fills Tile strips, the tiles in a strip sharing a height.
	TileFlowStrips TileFlow = iota
	// TileFlowColumns draws each tile at its own size in Tile columns, filled
	// greedily and strictly in order.
	TileFlowColumns
	// TileFlowPackedColumns draws each tile at its own size in Tile columns of
	// balanced height, a later small tile filling a gap under an earlier column.
	TileFlowPackedColumns

	// tileFlowCount ends the list; it is not a TileFlow.
	tileFlowCount
)

// DefaultTileFlow is the TileFlow when tile_flow is not set.
const DefaultTileFlow = TileFlowStrips

// tileFlowNames are the tile_flow names, indexed by TileFlow.
var tileFlowNames = [tileFlowCount]string{
	TileFlowStrips:        "strips",
	TileFlowColumns:       "columns",
	TileFlowPackedColumns: "packed-columns",
}

// String is the TileFlow's tile_flow name; empty for a value that is not a TileFlow.
func (f TileFlow) String() string {
	if f < 0 || f >= tileFlowCount {
		return ""
	}
	return tileFlowNames[f]
}

// TileFlowNames are the valid tile_flow values, in docs order.
func TileFlowNames() []string {
	return append([]string(nil), tileFlowNames[:]...)
}

// ParseTileFlow resolves a tile_flow name.
func ParseTileFlow(name string) (TileFlow, error) {
	for f, n := range tileFlowNames {
		if n == name {
			return TileFlow(f), nil
		}
	}
	return DefaultTileFlow, unknown("tile_flow", "flow", name, tileFlowNames[:])
}
