package cli

import (
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/config"
)

func TestBackgroundSyncKeepsTheRunsOverrides(t *testing.T) {
	ov, _, err := config.ParseOverrides([]string{"--stale-after", "1h", "search", "--no-warn-stale"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--config", "/etc/hh.toml", "--stale-after=1h", "--no-warn-stale", "sync", "--background"}
	if got := backgroundSyncArgs("/etc/hh.toml", ov); !reflect.DeepEqual(got, want) {
		t.Errorf("argv = %q, want %q", got, want)
	}
}

func TestBackgroundSyncWithoutOverridesIsUnchanged(t *testing.T) {
	want := []string{"--config", "/etc/hh.toml", "sync", "--background"}
	if got := backgroundSyncArgs("/etc/hh.toml", config.Overrides{}); !reflect.DeepEqual(got, want) {
		t.Errorf("argv = %q, want %q", got, want)
	}
}
