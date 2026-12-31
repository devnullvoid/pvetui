package ansible

import (
	"fmt"
	"strings"
)

// DefaultInventoryFilename returns the export name for the inventory source and format.
func DefaultInventoryFilename(inventory InventoryResult) string {
	if NormalizeInventorySource(inventory.Source) == InventorySourceProxmox {
		return "pvetui.proxmox.yml"
	}
	if NormalizeInventoryFormat(inventory.Format) == InventoryFormatYAML {
		return "pvetui-inventory.yml"
	}
	return "pvetui-inventory.ini"
}

// SetupGuide describes how to establish and verify SSH access for the inventory.
func SetupGuide(inventory InventoryResult) string {
	var b strings.Builder
	inventoryFile := DefaultInventoryFilename(inventory)

	b.WriteString("1. Generate a dedicated SSH key if you need one.\n")
	b.WriteString("   ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519_pvetui -C \"pvetui-ansible\"\n\n")

	b.WriteString("2. Copy the public key to a target host.\n")
	exampleUser := "ansible"
	exampleHost := "host.example.local"
	for _, host := range inventory.Hosts {
		user := strings.TrimSpace(host.Vars["ansible_user"])
		target := strings.TrimSpace(host.Vars["ansible_host"])
		if user == "" || target == "" || strings.HasPrefix(user, "-") {
			continue
		}
		exampleUser = user
		exampleHost = target
		break
	}
	target := strings.ReplaceAll(exampleUser+"@"+exampleHost, "'", "'\\''")
	_, _ = fmt.Fprintf(&b, "   ssh-copy-id -i ~/.ssh/id_ed25519_pvetui.pub '%s'\n", target)
	b.WriteString("\n")

	b.WriteString("3. Optionally set these defaults in ansible.cfg.\n")
	b.WriteString("   [defaults]\n")
	b.WriteString("   host_key_checking = True\n")
	b.WriteString("   timeout = 30\n")
	b.WriteString("\n")

	b.WriteString("4. Verify connectivity.\n")
	if NormalizeInventorySource(inventory.Source) == InventorySourceProxmox {
		b.WriteString("   export PROXMOX_PASSWORD=... # or PROXMOX_TOKEN_ID / PROXMOX_TOKEN_SECRET\n")
	}
	_, _ = fmt.Fprintf(&b, "   ansible -i ./%s all -m ping\n\n", inventoryFile)

	b.WriteString("5. Run a playbook.\n")
	_, _ = fmt.Fprintf(&b, "   ansible-playbook -i ./%s site.yml\n\n", inventoryFile)

	return b.String()
}
