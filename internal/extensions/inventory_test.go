package extensions

import (
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestProjectInventoryKeepsSourceProfiles(t *testing.T) {
	cfg := &config.Config{
		ActiveProfile: "site-a", User: "root",
		Profiles: map[string]config.ProfileConfig{"site-a": {SSHUser: "node-user", VMSSHUser: "guest-user"}},
	}
	nodes := []*api.Node{{Name: "pve", IP: "192.0.2.1", SourceProfile: "site-a"}, nil}
	guests := []*api.VM{{ID: 101, Node: "pve", SourceProfile: "site-a"}, {ID: 101, Node: "pve", SourceProfile: "site-b"}, nil}
	inventory := ProjectInventory(cfg, nodes, guests)
	if len(inventory.Nodes) != 1 || inventory.Nodes[0].IP != "192.0.2.1" || len(inventory.Guests) != 2 ||
		inventory.Guests[1].SourceProfile != "site-b" || inventory.Guests[1].Node != "pve" ||
		inventory.NodeSSHUser != "node-user" || inventory.GuestSSHUser != "guest-user" {
		t.Fatalf("unexpected projected inventory: %+v", inventory)
	}
}
