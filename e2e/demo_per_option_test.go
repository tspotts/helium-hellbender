package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Setting with a few values is shown by one tape and one GIF per value, so a
// reader can compare them side by side: the values sit in one table row of
// docs/ui.md, and docs/configuration.md links each of them.
var perOptionDemos = []struct {
	setting string   // the Setting, and the prefix of every tape and GIF
	flag    string   // the flag the tapes type
	values  []string // in the order the docs list them
}{
	{"picker_layout", "--picker-layout", []string{"stacked", "side-by-side", "auto"}},
	{"tile_flow", "--tile-flow", []string{"strips", "columns", "packed-columns"}},
	{"picker_empty_choices", "--picker-empty-choices", []string{"dim", "hide", "keep"}},
	{"picker_selection", "--picker-selection", []string{"marker", "bar", "focus", "tint", "arrows"}},
}

func TestPerOptionDemosHaveOneTapeAndGIFPerValue(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, d := range perOptionDemos {
		// The one long loop of every value is gone.
		for _, ext := range []string{".tape", ".gif"} {
			if _, err := os.Stat(filepath.Join(root, "docs/assets/demos", d.setting+ext)); err == nil {
				t.Errorf("docs/assets/demos/%s%s still exists; each value has its own", d.setting, ext)
			}
		}
		for _, v := range d.values {
			name := d.setting + "_" + v
			b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos", name+".tape"))
			if err != nil {
				t.Fatal(err)
			}
			src := string(b)
			contains(t, src, "Output docs/assets/demos/"+name+".gif")
			// It types its own value as a flag and no other value of the Setting.
			contains(t, src, `Type "hh `+d.flag+" "+v)
			if n := strings.Count(src, `Type "hh `+d.flag+" "); n != 1 {
				t.Errorf("%s.tape runs %s %d times, want once", name, d.flag, n)
			}
			notContains(t, src, d.setting+" = ")
			checkDemoGIF(t, name+".gif", "docs/ui.md", "docs/configuration.md")
		}
	}
}

func TestPerOptionDemosSitSideBySideInUIDocAndAreOnlyLinkedFromConfigDoc(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	ui, err := os.ReadFile(filepath.Join(root, "docs/ui.md"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(filepath.Join(root, "docs/configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range perOptionDemos {
		// One table row holds the image of every value, in the documented order.
		found := false
		for _, line := range strings.Split(string(ui), "\n") {
			at, ok := 0, strings.HasPrefix(line, "|")
			for _, v := range d.values {
				i := strings.Index(line[at:], "](assets/demos/"+d.setting+"_"+v+".gif)")
				if i < 0 {
					ok = false
					break
				}
				at += i + 1
			}
			if ok {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("docs/ui.md has no table row with the %s images of %v side by side", d.setting, d.values)
		}
		// The table has a header naming the flag for each value.
		for _, v := range d.values {
			contains(t, string(ui), "`"+d.flag+" "+v+"`")
		}
	}
	// The configuration doc only links; it embeds no image.
	notContains(t, string(cfg), "![")
}
