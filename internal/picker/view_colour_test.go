package picker

import "testing"

// Every Source type's Tile badge and border are tinted with a colour of its
// own; only a type the Picker does not know falls back to grey.
func TestEachSourceTypeHasItsOwnTileColour(t *testing.T) {
	fallback := sourceColor("some-unknown-type")
	seen := map[string]string{}
	for _, typ := range []string{"inventory", "chef", "gcp", "relbase"} {
		c := sourceColor(typ)
		if c == fallback {
			t.Errorf("%s tiles are tinted with the grey fallback", typ)
		}
		if other, dup := seen[string(c)]; dup {
			t.Errorf("%s and %s tiles share the colour %s", typ, other, c)
		}
		seen[string(c)] = typ
	}
}
