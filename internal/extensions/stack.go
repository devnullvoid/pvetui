package extensions

import "encoding/json"

// StackRequest describes preflight or command preparation for a stack installer.
type StackRequest struct {
	Reference    string            `json:"reference"`
	Prepared     json.RawMessage   `json:"prepared,omitempty"`
	SSHUser      string            `json:"ssh_user,omitempty"`
	Overrides    map[string]string `json:"overrides,omitempty"`
	HostDefaults bool              `json:"host_defaults,omitempty"`
}

// StackResult returns opaque installer metadata or a command for the resolved node.
type StackResult struct {
	Prepared json.RawMessage `json:"prepared,omitempty"`
	Command  string          `json:"command,omitempty"`
}
