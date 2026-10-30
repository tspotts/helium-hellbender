package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/lock"
	"github.com/tspotts/helium-hellbender/internal/picker"
)

func TestPickerWatchesTheSyncLock(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	connectWith("--dry-run")
	if got.Sync == nil {
		t.Fatal("the Picker was given no SyncWatch")
	}
	if got.Sync.Probe() {
		t.Error("no Sync is running, but the probe says one is")
	}
	l, ok, err := lock.TryAcquire(lockPath())
	if err != nil || !ok {
		t.Fatalf("acquire: %v %v", ok, err)
	}
	if !got.Sync.Probe() {
		t.Error("a Sync holds the lock, but the probe says none is running")
	}
	l.Release()
	if got.Sync.Probe() {
		t.Error("the Sync ended, but the probe still says one is running")
	}
}

func TestPickerReloadPicksUpHostsASyncAdded(t *testing.T) {
	var names []string
	var before int
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		before = len(m.Matches)
		// A Sync runs while the Picker is open, as a background one would.
		inv := filepath.Join(filepath.Dir(os.Getenv("HH_CONFIG")), "inv.ini")
		os.WriteFile(inv, []byte("web1.example.com ansible_host=10.0.0.5\nnew9.example.com ansible_host=10.0.0.9\n"), 0o600)
		if code, _, errs := connectWith("sync"); code != 0 {
			t.Errorf("sync: %d %s", code, errs)
		}
		r, err := m.Sync.Reload()
		if err != nil {
			t.Error(err)
			return picker.Action{Kind: picker.ActionCancel}, nil
		}
		for _, h := range r.Search("") {
			names = append(names, h.Name)
		}
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	connectWith("--dry-run")
	if strings.Join(names, ",") != "new9.example.com,web1.example.com" {
		t.Errorf("reloaded Hosts %v", names)
	}
	if before != 3 {
		t.Errorf("the Picker opened over %d Hosts", before)
	}
}

func TestPickerReloadFooterFollowsWarnStale(t *testing.T) {
	var footer string
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		r, err := m.Sync.Reload()
		if err != nil {
			t.Error(err)
		}
		footer = r.Footer
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	oldFooter := staleFooter
	staleFooter = func(a *app, loaded loadResult) string { return "marker" }
	t.Cleanup(func() { staleFooter = oldFooter })
	connectWith("--dry-run")
	if footer != "marker" {
		t.Errorf("the reloaded Footer %q did not come from staleFooter", footer)
	}
}

func TestSpawnedSyncExitIsReported(t *testing.T) {
	truePath, err := exec.LookPath("true")
	if err != nil {
		t.Skip("no true(1)")
	}
	old := executable
	executable = func() (string, error) { return truePath, nil }
	t.Cleanup(func() { executable = old })
	exit := (&app{}).spawnBackgroundSync()
	if exit == nil {
		t.Fatal("no exit channel for a Sync that started")
	}
	select {
	case <-exit:
	case <-time.After(5 * time.Second):
		t.Fatal("the channel never closed after the child exited")
	}
}

func TestNoExitChannelWhenTheSyncCannotStart(t *testing.T) {
	old := executable
	executable = func() (string, error) { return filepath.Join(t.TempDir(), "missing"), nil }
	t.Cleanup(func() { executable = old })
	if exit := (&app{}).spawnBackgroundSync(); exit != nil {
		t.Error("a Sync that never started should have no exit channel")
	}
}
