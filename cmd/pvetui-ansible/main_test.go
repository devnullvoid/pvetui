package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func TestToolkitExportsProjectedInventory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.yml"), []byte("inventory_format: ini\ndefault_user: automation\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "export.ini")
	if err := os.WriteFile(path, []byte("old inventory"), 0o644); err != nil { // #nosec G306 -- Non-sensitive test fixture.
		t.Fatal(err)
	}
	payload, err := json.Marshal(extensions.Input{
		Inventory: &extensions.Inventory{
			Nodes: []extensions.Node{{Name: "pve", IP: "192.0.2.1", Online: true, SourceProfile: "lab"}},
			Guests: []extensions.Guest{
				{ID: 101, Name: "demo", Node: "pve", SourceProfile: "lab", Type: "lxc", Status: "running", Tags: "infra"},
				{ID: 102, Name: "template", Node: "pve", Type: "qemu", Template: true},
			},
		},
		Values: map[string]string{"mode": "save", "path": path},
	})
	if err != nil {
		t.Fatal(err)
	}
	var in, out bytes.Buffer
	if err := json.NewEncoder(&in).Encode(extensions.Request{ProtocolVersion: 1, Action: "toolkit", DataDir: dir, Input: payload}); err != nil {
		t.Fatal(err)
	}
	in.WriteString("{\"type\":\"host_response\",\"id\":\"legacy\",\"result\":\"\"}\n")
	if err := report(&in, &out); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&out)
	var hostRequest json.RawMessage
	if err := decoder.Decode(&hostRequest); err != nil {
		t.Fatal(err)
	}
	var result extensions.Table
	if err := decoder.Decode(&result); err != nil || len(result.Rows) != 1 || result.Rows[0][0] != "Inventory saved to "+path {
		t.Fatalf("unexpected export response: %+v (%v)", result, err)
	}
	// #nosec G304 -- The inventory is generated in a test-owned directory.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("exported inventory permissions = %o", info.Mode().Perm())
	}
	text := string(data)
	for _, want := range []string{"[proxmox_nodes]", "node_pve", "192.0.2.1", "guest_101_demo", "[tag_infra]", "automation", "pvetui_source_profile=lab"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in inventory:\n%s", want, text)
		}
	}
	if strings.Contains(text, "template") {
		t.Fatalf("template included in inventory:\n%s", text)
	}
}
