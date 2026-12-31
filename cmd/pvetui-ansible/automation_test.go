package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/extensions"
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

func TestRunFormTargetSearchReturnsToEditableLimit(t *testing.T) {
	for _, title := range []string{runPing, runAdhoc, runPlaybook, bootstrapAccess} {
		t.Run(title, func(t *testing.T) {
			hosts := []ansible.InventoryHost{{Alias: "pve", GroupNames: []string{"proxmox_nodes"}}}
			fields := automationForm(title, hosts, "all")
			var replies, requests bytes.Buffer
			encoder := json.NewEncoder(&replies)
			for _, reply := range []struct{ id, result string }{
				{"run-options", `{"target":"Find a host or group…","scope":"nodes","limit":"proxmox_nodes","timeout":"10m"}`},
				{"target-choice", "pve"},
				{"run-options", `{"target":"(manual/custom)","scope":"nodes","limit":"edited","timeout":"10m"}`},
			} {
				if err := encoder.Encode(map[string]string{"type": "host_response", "id": reply.id, "result": reply.result}); err != nil {
					t.Fatal(err)
				}
			}
			values, err := promptRunOptions(json.NewDecoder(&replies), json.NewEncoder(&requests), "run-options", title, fields, hosts)
			if err != nil {
				t.Fatal(err)
			}
			decoder := json.NewDecoder(&requests)
			var form struct {
				Form []extensions.FormField `json:"form"`
			}
			for range 3 {
				if err := decoder.Decode(&form); err != nil {
					t.Fatal(err)
				}
			}
			reopened := make(map[string]string)
			for _, field := range form.Form {
				reopened[field.ID] = field.Value
			}
			if reopened["limit"] != "pve" || reopened["timeout"] != "10m" {
				t.Fatalf("search did not restore form values: %v", reopened)
			}
			if limit, err := runLimit(values); err != nil || limit != "edited" {
				t.Fatalf("limit = %q (%v), want edited", limit, err)
			}
		})
	}
}
