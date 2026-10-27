package config

import (
	"errors"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// SetSettings writes changes into the [settings] table of the config at path.
func SetSettings(path string, changes []settings.Change) error {
	return errors.New("not implemented")
}
