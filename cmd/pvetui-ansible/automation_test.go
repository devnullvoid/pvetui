package main

import (
	"testing"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/ansible"
)

func TestDefaultLimitResolvesDuplicateGuestAcrossProfiles(t *testing.T) {
	inventory := &extensions.Inventory{
		SelectedGuest: &extensions.Guest{ID: 101, Node: "pve", SourceProfile: "b"},
	}
	hosts := []ansible.InventoryHost{
		{Alias: "guest_a", Vars: map[string]string{"pvetui_kind": "guest", "pvetui_guest_id": "101", "pvetui_node": "pve", "pvetui_source_profile": "a"}},
		{Alias: "guest_b", Vars: map[string]string{"pvetui_kind": "guest", "pvetui_guest_id": "101", "pvetui_node": "pve", "pvetui_source_profile": "b"}},
	}
	if got := defaultLimit(inventory, hosts, "selection"); got != "guest_b" {
		t.Fatalf("default limit = %q, want guest_b", got)
	}
	if got, err := runLimit(map[string]string{"scope": "nodes", "limit": "guest_b"}); err != nil || got != "proxmox_nodes" {
		t.Fatalf("explicit scope = %q (%v), want proxmox_nodes", got, err)
	}
}
