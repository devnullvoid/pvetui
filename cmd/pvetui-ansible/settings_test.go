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
	initial, err := readInventorySettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(`{"type":"host_response","id":"settings-form","result":"{\"source\":\"community_proxmox\",\"format\":\"yaml\",\"style\":\"compact\",\"user\":\"ansible\",\"key\":\"\",\"limit\":\"selection\"}"}`))
	saved, err := editSettings(decoder, json.NewEncoder(io.Discard), dir, initial)
	if err != nil || !saved {
		t.Fatalf("edit saved=%v (%v)", saved, err)
	}
	got, err := readInventorySettings(dir)
	if err != nil || got.InventorySource != "community_proxmox" || !got.CommunityProxmox.WantFacts ||
		got.DefaultUser != "ansible" || got.Env["ANSIBLE_HOST_KEY_CHECKING"] != "True" {
		t.Fatalf("unexpected saved settings (%v)", err)
	}
}
