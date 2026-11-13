package picker

import "github.com/tspotts/helium-hellbender/internal/settings"

// ClipFloorSeconds is the shortest a gallery clip of an animated style plays.
const ClipFloorSeconds = 4.0

// ClipSeconds is how long the demo clip of style s plays its animation, 0 for a
// static style. UNIMPLEMENTED: the test comes first.
func ClipSeconds(s settings.Highlight) float64 { return 0 }
