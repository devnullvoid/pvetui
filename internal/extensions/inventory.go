package extensions

import (
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/pkg/api"
)

// Inventory is a read-only snapshot of the active connection's nodes and guests.
type Inventory struct {
	Nodes        []Node  `json:"nodes"`
	Guests       []Guest `json:"guests"`
	NodeSSHUser  string  `json:"node_ssh_user"`
	GuestSSHUser string  `json:"guest_ssh_user"`
}

// Node is the read-only node information available in an inventory snapshot.
type Node struct {
	Name          string `json:"name"`
	IP            string `json:"ip,omitempty"`
	Online        bool   `json:"online"`
	SourceProfile string `json:"source_profile,omitempty"`
}

// ProjectInventory copies visible cluster resources and SSH usernames into the plugin schema.
func ProjectInventory(cfg *config.Config, nodes []*api.Node, guests []*api.VM) *Inventory {
	ssh := cfg.ResolveSSHSettings("")
	nodeUser := strings.TrimSpace(ssh.SSHUser)
	if nodeUser == "" {
		nodeUser = strings.TrimSpace(cfg.GetUser())
	}
	if nodeUser == "" {
		nodeUser = "root"
	}
	guestUser := strings.TrimSpace(ssh.VMSSHUser)
	if guestUser == "" {
		guestUser = nodeUser
	}
	inventory := &Inventory{
		Nodes: make([]Node, 0, len(nodes)), Guests: make([]Guest, 0, len(guests)),
		NodeSSHUser: nodeUser, GuestSSHUser: guestUser,
	}
	for _, node := range nodes {
		if node != nil {
			inventory.Nodes = append(inventory.Nodes, Node{Name: node.Name, IP: node.IP, Online: node.Online, SourceProfile: node.SourceProfile})
		}
	}
	for _, guest := range guests {
		if guest != nil {
			inventory.Guests = append(inventory.Guests, projectGuest(guest))
		}
	}
	return inventory
}
