package picker

import "github.com/tspotts/helium-hellbender/internal/settings"

// SaveThemeFunc writes the Settings the user changed in the Theme modal to the
// config file and returns where it wrote them.
type SaveThemeFunc func(changes []settings.Change) (dest string, err error)

// ThemeOpen reports whether the Theme modal is drawn over the Picker.
func (m Model) ThemeOpen() bool { return false }

// SetAutocomplete turns Tab completion on or off for the Picker.
func (m *Model) SetAutocomplete(on bool) {}

// Autocomplete reports whether Tab completion is on.
func (m Model) Autocomplete() bool { return false }
