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
	EmptyChoices EmptyChoices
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
