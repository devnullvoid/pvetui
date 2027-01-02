package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/wire"
)

func TestDynamicInventoryCredentialsStayScoped(t *testing.T) {
	const metadata = `{"type":"host_response","id":"profile","result":{"address":"https://pve/api2/json","user":"svc","realm":"pve","token_id":"automation"}}`
	const auth = `{"type":"host_response","id":"profile","result":{"address":"https://pve/api2/json","user":"svc","realm":"pve","token_id":"automation","token_secret":"example-secret"}}`
	tests := []struct {
		name    string
		url     string
		env     map[string]string
		execute bool
	}{
		{name: "save"},
		{name: "same profile", execute: true},
		{name: "different endpoint", url: "https://other", execute: true},
		{name: "environment overrides endpoint", env: map[string]string{"PROXMOX_URL": "https://other"}, execute: true},
		{name: "environment overrides identity", env: map[string]string{"PROXMOX_TOKEN_ID": "other"}, execute: true},
		{name: "explicit credentials", env: map[string]string{"PROXMOX_TOKEN_SECRET": "custom"}, execute: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			in := json.NewDecoder(strings.NewReader(metadata + "\n" + auth))
			inventory, err := resolveDynamicInventory(in, json.NewEncoder(&out), &wire.Inventory{},
				inventorySettings{CommunityProxmox: ansible.CommunityProxmoxConfig{URL: tc.url}, Env: tc.env}, tc.execute)
			if err != nil {
				t.Fatal(err)
			}
			inherited := inventory.Env["PROXMOX_TOKEN_SECRET"] == "example-secret"
			requested := strings.Contains(out.String(), `"include_credentials":true`)
			if want := tc.name == "same profile"; inherited != want || requested != want {
				t.Fatalf("inherited=%v requested=%v, want %v", inherited, requested, want)
			}
			if strings.Contains(inventory.Text, "example-secret") || !strings.Contains(inventory.Text, "plugin: community.proxmox.proxmox") {
				t.Fatal("dynamic inventory export has unexpected fields")
			}
		})
	}
}
