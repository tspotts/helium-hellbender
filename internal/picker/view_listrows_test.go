package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// drawnListRows counts the Host list rows in a View: the lines that start with
// a Host name after the two-cell marker. Nothing in the Host detail has one.
func drawnListRows(view string) int {
	n := 0
	for _, l := range strings.Split(strip(view), "\n") {
		if strings.HasPrefix(l, "▌ host-") || strings.HasPrefix(l, "  host-") {
			n++
		}
	}
	return n
}

func TestHostListRowsEqualsTheRowsViewDraws(t *testing.T) {
	var hs []model.Host
	for i := 0; i < 30; i++ {
		hs = append(hs, named(fmt.Sprintf("host-%02d", i)))
	}
	for name, layout := range map[string]settings.Layout{"stacked": settings.LayoutStacked, "side-by-side": settings.LayoutSideBySide} {
		for _, width := range []int{40, 80, 120} {
			for _, height := range []int{1, 2, 3, 4, 5, 8, 12, 24, 50} {
				for _, cursor := range []int{0, 7, 29} {
					m := New(fixedHosts(hs...), "")
					m.Options.Layout = layout
					m.Cursor = cursor
					got, want := m.HostListRows(width, height), drawnListRows(m.View(width, height))
					if got != want {
						t.Errorf("%s w=%d h=%d cursor=%d: HostListRows = %d, View draws %d", name, width, height, cursor, got, want)
					}
				}
			}
		}
	}
}
