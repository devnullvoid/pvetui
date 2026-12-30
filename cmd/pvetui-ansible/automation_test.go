package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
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

func TestInventoryTargetPickerFindsHostsBeyondQuickChoices(t *testing.T) {
	hosts := make([]ansible.InventoryHost, 40)
	for i := range hosts {
		hosts[i] = ansible.InventoryHost{Alias: fmt.Sprintf("node_%02d", i), GroupNames: []string{"proxmox_nodes"}}
	}
	values := map[string]string{"target": searchInventoryTarget}
	response := strings.NewReader(`{"type":"host_response","id":"target-choice","result":"node_39"}`)
	var out bytes.Buffer
	if err := chooseInventoryTarget(json.NewDecoder(response), json.NewEncoder(&out), values, hosts); err != nil {
		t.Fatal(err)
	}
	if values["target"] != "node_39" || !strings.Contains(out.String(), `"node_39"`) ||
		!strings.Contains(out.String(), `"proxmox_nodes"`) {
		t.Fatal("complete host and group choices were not available")
	}
}
