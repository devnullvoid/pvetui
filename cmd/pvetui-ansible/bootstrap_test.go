package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func TestBootstrapDefaultsToCheckAndCleansStagedFiles(t *testing.T) {
	const reply = `{"type":"host_response","id":"terminal","result":{"exit_code":0}}`
	var out bytes.Buffer
	input := extensions.Input{
		Inventory: &extensions.Inventory{
			Nodes: []extensions.Node{{Name: "pve", IP: "127.0.0.1", Online: true}},
		},
		Values: map[string]string{"terminal": "true", "scope": "nodes"},
	}
	settings := inventorySettings{Bootstrap: ansible.BootstrapConfig{Enabled: true, Username: "automation", Parallelism: 4}}
	inventory := renderInventory(input.Inventory, settings)
	result, err := runBootstrap(json.NewDecoder(strings.NewReader(reply)), json.NewEncoder(&out), input, inventory, settings, false, false)
	if err != nil || result.Title != bootstrapDryRun+" · Terminal Result" || result.CommandFailed {
		t.Fatalf("unexpected bootstrap result: %+v (%v)", result, err)
	}
	var request struct {
		Terminal extensions.LocalTerminalRequest `json:"terminal"`
	}
	if err := json.NewDecoder(&out).Decode(&request); err != nil {
		t.Fatal(err)
	}
	args := request.Terminal.Args
	if request.Terminal.Executable != "ansible-playbook" || len(args) < 3 ||
		!slices.Contains(args, "--check") || !strings.Contains(strings.Join(args, " "), "--limit proxmox_nodes") {
		t.Fatalf("unexpected bootstrap invocation: %+v", request)
	}
	for _, path := range args[1:3] {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("staged file survived bootstrap: %s (%v)", path, err)
		}
	}
}
