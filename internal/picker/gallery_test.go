package picker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// galleryAsset is the demo file name a style must have: a still for a static
// style, a GIF for an animated one.
func galleryAsset(h settings.Highlight) string {
	if Animated(h) {
		return h.String() + ".gif"
	}
	return h.String() + ".png"
}

// The test checks that each file is present and never reads it, so it passes on
// a checkout without git-lfs, where the files are small pointer files.
func TestEveryHighlightStyleHasADemoInTheGallery(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "assets", "demos", "highlight")
	for _, name := range settings.HighlightNames() {
		h, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, galleryAsset(h))); err != nil {
			t.Errorf("style %s has no demo: %v (run make demos)", name, err)
		}
	}
}

func TestTheGalleryPageShowsEveryStyleAndTheUIDocLinksToIt(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "highlight-gallery.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range settings.HighlightNames() {
		h, _ := settings.ParseHighlight(name)
		if !strings.Contains(string(page), "## `\""+name+"\"`") {
			t.Errorf("gallery has no section for %s", name)
		}
		if !strings.Contains(string(page), "(assets/demos/highlight/"+galleryAsset(h)+")") {
			t.Errorf("gallery does not show %s", galleryAsset(h))
		}
	}
	ui, err := os.ReadFile(filepath.Join("..", "..", "docs", "ui.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ui), "(highlight-gallery.md)") {
		t.Error("docs/ui.md does not link to highlight-gallery.md")
	}
}
