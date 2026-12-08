package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/settings"
)

func TestSettingsViewAndKeyLifecycle(t *testing.T) {
	data := settings.Data{Keys: make(map[string]string)}
	view := publicSettings(data)
	first := view.Selection
	secondProvider := view.Providers[1]
	second := Selection{secondProvider.ID, secondProvider.Models[0].ID, "default"}
	firstKey, secondKey := "test-first-secret", "test-second-secret"

	for _, change := range []struct {
		selected Selection
		key      string
	}{{first, firstKey}, {second, secondKey}, {first, ""}} {
		if err := updateSelection(&data, change.selected, change.key, false); err != nil {
			t.Fatal(err)
		}
	}
	view = publicSettings(data)
	if view.Selection != first || !view.HasKey[first.Provider] || !view.HasKey[second.Provider] || data.Keys[first.Provider] != firstKey {
		t.Fatal("changing providers or saving with a blank key lost a credential")
	}
	payload, err := json.Marshal(view)
	if err != nil || strings.Contains(string(payload), firstKey) || strings.Contains(string(payload), secondKey) {
		t.Fatal("settings view should contain only public information")
	}
	if err := updateSelection(&data, first, "test-replacement", false); err != nil || data.Keys[first.Provider] != "test-replacement" {
		t.Fatal("replacement key did not take effect")
	}
	if err := updateSelection(&data, first, "", true); err != nil || publicSettings(data).HasKey[first.Provider] || data.Keys[second.Provider] != secondKey {
		t.Fatal("deletion must apply only to the selected provider")
	}
}

func TestInvalidSettingsKeepPreviousKey(t *testing.T) {
	data := settings.Data{Keys: make(map[string]string)}
	valid := publicSettings(data).Selection
	for _, change := range []struct {
		selected Selection
		key      string
		remove   bool
	}{
		{Selection{"other", valid.Model, valid.Effort}, "test-secret", false},
		{valid, "test-secret\nheader", false},
		{valid, "test-secret", true},
	} {
		err := updateSelection(&data, change.selected, change.key, change.remove)
		if err == nil || strings.Contains(err.Error(), "test-secret") || len(data.Keys) != 0 || data.Provider != "" {
			t.Fatal("invalid update must leave settings unchanged and keep errors free of keys")
		}
	}
}
