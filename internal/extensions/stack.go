package extensions

import "encoding/json"

// StackRequest describes preflight or command preparation for a stack installer.
type StackRequest struct {
	ValidateOnly bool              `json:"validate_only,omitempty"`
	Guest        *StackGuest       `json:"guest,omitempty"`
	Reference    string            `json:"reference"`
	Prepared     json.RawMessage   `json:"prepared,omitempty"`
	SSHUser      string            `json:"ssh_user,omitempty"`
	Overrides    map[string]string `json:"overrides,omitempty"`
	HostDefaults bool              `json:"host_defaults,omitempty"`
}

// StackGuest describes the host-owned guest identity and provisioning settings.
type StackGuest struct {
	VMID         int    `json:"vmid"`
	Hostname     string `json:"hostname"`
	PendingTag   string `json:"pending_tag"`
	RootStorage  string `json:"root_storage"`
	ImageStorage string `json:"image_storage"`
	Bridge       string `json:"bridge"`
	IPv4         string `json:"ipv4"`
	Gateway      string `json:"gateway,omitempty"`
	Cores        int    `json:"cores,omitempty"`
	MemoryMB     int    `json:"memory_mb,omitempty"`
	RootSizeGB   int    `json:"root_size_gb,omitempty"`
	VLAN         int    `json:"vlan,omitempty"`
}

// StackResult returns opaque installer metadata or a command for the resolved node.
type StackResult struct {
	Prepared json.RawMessage `json:"prepared,omitempty"`
	Command  string          `json:"command,omitempty"`
}
