package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditSettingsKeepsExistingToolOptions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yml")
	const settings = "community_proxmox:\n  want_facts: true\nenv:\n  ANSIBLE_HOST_KEY_CHECKING: 'True'\n"
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	initial, err := readInventorySettings(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(`{"type":"host_response","id":"settings-form","result":"{\"source\":\"community_proxmox\",\"format\":\"yaml\",\"style\":\"compact\",\"user\":\"ansible\",\"key\":\"\",\"limit\":\"selection\"}"}`))
	saved, err := editSettings(decoder, json.NewEncoder(io.Discard), dir, initial)
	if err != nil || !saved {
		t.Fatalf("edit saved=%v (%v)", saved, err)
	}
	got, err := readInventorySettings(dir, "")
	if err != nil || got.InventorySource != "community_proxmox" || !got.CommunityProxmox.WantFacts ||
		got.DefaultUser != "ansible" || got.Env["ANSIBLE_HOST_KEY_CHECKING"] != "True" {
		t.Fatalf("unexpected saved settings (%v)", err)
	}
}

func TestPluginSettingsOverrideMigratedSettings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.yml"), []byte("inventory_format: yaml\nask_pass: false\nenv: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const legacy = "inventory_format: ini\ndefault_user: legacy-user\nask_pass: true\nenv:\n  EXTRA: yes\nbootstrap:\n  create_home: false\n"
	settings, err := readInventorySettings(dir, legacy)
	if err != nil || settings.InventoryFormat != "yaml" || settings.DefaultUser != "legacy-user" || settings.AskPass ||
		len(settings.Env) != 0 || settings.Bootstrap.CreateHome || !settings.Bootstrap.ExcludeWindowsGuests {
		t.Fatalf("unexpected migration overlay (%v)", err)
	}
}
