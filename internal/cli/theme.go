package cli

import (
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// saveTheme is what Enter in the Picker's Theme modal does: write the changed
// Settings into the config file this run loaded.
func (a *app) saveTheme(changes []settings.Change) (string, error) {
	if err := config.SetSettings(a.cfgPath, changes); err != nil {
		return "", err
	}
	return a.cfgPath, nil
}
