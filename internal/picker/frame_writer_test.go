package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/vt"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

type testFrame struct {
	name  string
	lines []string
	w, h  int
}

// viewFrame is m's View as the frame lines the Picker draws.
func viewFrame(name string, m Model, w, h int) testFrame {
	return testFrame{name, strings.Split(strings.TrimRight(m.View(w, h), "\n"), "\n"), w, h}
}

// fullRepaint is the reference: clear the screen and write every row.
func fullRepaint(lines []string) string {
	var b strings.Builder
	b.WriteString("\x1b[2J")
	for i, l := range lines {
		fmt.Fprintf(&b, "\x1b[%d;1H%s\x1b[m", i+1, l)
	}
	return b.String()
}

// The writer's output, replayed into a terminal emulator frame after frame,
// must leave the screen a full repaint of that frame would: same cells, same
// styles, whatever the previous frame was.
func TestFrameWriterMatchesFullRepaint(t *testing.T) {
	hs := denseHosts(600, 120)
	model := func(query string, hl settings.Highlight, l settings.Layout, phase int) Model {
		m := New(func(q string) []model.Host { return search.Run(hs, search.Parse(q)) }, query)
		m.Options.Highlight, m.Options.Layout, m.Phase, m.CaretOn = hl, l, phase, true
		return m
	}
	var frames []testFrame
	for p := 0; p < 6; p++ {
		frames = append(frames, viewFrame(fmt.Sprintf("plasma phase %d", p), model("dbpaymentsshard", settings.HighlightPlasma, settings.LayoutSideBySide, p), 160, 40))
	}
	frames = append(frames,
		viewFrame("query changed", model("dbpaymentsshard00", settings.HighlightPlasma, settings.LayoutSideBySide, 6), 160, 40),
		viewFrame("static underline", model("webfrontend", settings.HighlightUnderline, settings.LayoutSideBySide, 0), 160, 40),
		viewFrame("narrower and shorter", model("dbpaymentsshard", settings.HighlightPlasma, settings.LayoutSideBySide, 7), 100, 30),
		viewFrame("stacked", model("dbpaymentsshard", settings.HighlightRainbow, settings.LayoutStacked, 8), 100, 30),
		viewFrame("no matches", model("zzzzzz", settings.HighlightPlasma, settings.LayoutSideBySide, 9), 100, 30),
		testFrame{"a row shrinks", []string{"abcdefghij", "klmnop"}, 20, 2},
		testFrame{"a row shrinks more", []string{"abc", "klmnop"}, 20, 2},
		testFrame{"a row grows back", []string{"abcdefghijklmnopqrst", "klmnop"}, 20, 2},
		testFrame{"styled runs", []string{"\x1b[1;31mred\x1b[m plain \x1b[38;2;1;2;3mrgb\x1b[mtail", "second"}, 30, 2},
		testFrame{"one run changes", []string{"\x1b[1;31mred\x1b[m plain \x1b[38;2;9;9;9mrgb\x1b[mtail", "second"}, 30, 2},
		testFrame{"wide runes", []string{"日本語 host", "áb é"}, 30, 2},
		testFrame{"wide runes move", []string{"x日本語 host", "ab́ é"}, 30, 2},
		testFrame{"hyperlink falls back", []string{"\x1b]8;;http://example.com\x07link\x1b]8;;\x07 after", "second"}, 30, 2},
		testFrame{"hyperlink changes", []string{"\x1b]8;;http://example.org\x07link\x1b]8;;\x07 after", "second"}, 30, 2},
		testFrame{"full-width hyperlink row", []string{"\x1b]8;;http://example.org/a/long/url/that/is/not/cells\x07abcdefghijklmnopqrstuvwxyz1234\x1b]8;;\x07", "second"}, 30, 2},
		testFrame{"shorter hyperlink row", []string{"\x1b]8;;http://example.org/a/long/url/that/is/not/cells\x07abcdef\x1b]8;;\x07", "second"}, 30, 2},
		testFrame{"unchanged", []string{"\x1b]8;;http://example.org\x07link\x1b]8;;\x07 after", "second"}, 30, 2},
	)

	fw := newFrameWriter()
	var got, want *vt.Emulator
	for _, f := range frames {
		if got == nil || got.Width() != f.w || got.Height() != f.h {
			got, want = vt.NewEmulator(f.w, f.h), vt.NewEmulator(f.w, f.h)
		}
		got.WriteString(fw.Write(f.lines, f.w, f.h))
		want.WriteString(fullRepaint(f.lines))
		if g, w := got.Render(), want.Render(); g != w {
			t.Fatalf("%s: screen differs from a full repaint\n got:\n%s\nwant:\n%s", f.name, g, w)
		}
	}
}
