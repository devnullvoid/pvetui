package wire

import (
	"encoding/json"
	"strings"
	"unicode"
)

const (
	LegacySettingsOperation    = "settings.legacy"
	ProfileConnectionOperation = "profile.connection"
	TargetTerminalOperation    = "target.terminal"
	LocalTerminalOperation     = "local.terminal"
	InventoryScriptOperation   = "inventory.script"
	CLISSHOperation            = "cli.ssh"
	SettingsProtectOperation   = "settings.protect"
	SettingsUnprotectOperation = "settings.unprotect"
	CacheGetOperation          = "cache.get"
	CacheSetOperation          = "cache.set"
	CacheDeleteOperation       = "cache.delete"
	CacheClearOperation        = "cache.clear"
	LogWriteOperation          = "log.write"
)

type Request struct {
	ProtocolVersion int             `json:"protocol_version"`
	DataDir         string          `json:"data_dir"`
	Action          string          `json:"action"`
	Input           json.RawMessage `json:"input"`
}

type Input struct {
	Inventory      *Inventory        `json:"inventory,omitempty"`
	Values         map[string]string `json:"values,omitempty"`
	SSHUser        string            `json:"ssh_user,omitempty"`
	LegacyProfiles map[string]string `json:"legacy_profiles,omitempty"`
	Profiles       []string          `json:"profiles,omitempty"`
	SourceProfile  string            `json:"source_profile,omitempty"`
	Node           string            `json:"node,omitempty"`
	Guest          *Guest            `json:"guest,omitempty"`
	Guests         []Guest           `json:"guests,omitempty"`
}

type Inventory struct {
	SelectedNode  *Node   `json:"selected_node,omitempty"`
	SelectedGuest *Guest  `json:"selected_guest,omitempty"`
	Nodes         []Node  `json:"nodes"`
	Guests        []Guest `json:"guests"`
	NodeSSHUser   string  `json:"node_ssh_user"`
	GuestSSHUser  string  `json:"guest_ssh_user"`
}

type Node struct {
	Name          string `json:"name"`
	IP            string `json:"ip,omitempty"`
	Online        bool   `json:"online"`
	SourceProfile string `json:"source_profile,omitempty"`
}

type Guest struct {
	Node          string  `json:"node,omitempty"`
	SourceProfile string  `json:"source_profile,omitempty"`
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	Status        string  `json:"status"`
	Template      bool    `json:"template,omitempty"`
	CPU           float64 `json:"cpu,omitempty"`
	Mem           int64   `json:"mem,omitempty"`
	MaxMem        int64   `json:"max_mem,omitempty"`
	Uptime        int64   `json:"uptime,omitempty"`
	IP            string  `json:"ip,omitempty"`
	Tags          string  `json:"tags,omitempty"`
	OSType        string  `json:"os_type,omitempty"`
	AgentStatus   string  `json:"agent_status,omitempty"`
}

type Table struct {
	Title         string       `json:"title,omitempty"`
	Columns       []string     `json:"columns"`
	Rows          [][]string   `json:"rows"`
	RowGuests     []*GuestRef  `json:"row_guests,omitempty"`
	ColumnStyles  []string     `json:"column_styles,omitempty"`
	Toggle        *TableToggle `json:"toggle,omitempty"`
	SortKeys      []TableSort  `json:"sort_keys,omitempty"`
	TotalColumns  []int        `json:"total_columns,omitempty"`
	OutputView    bool         `json:"output_view,omitempty"`
	CommandFailed bool         `json:"failed,omitempty"`
	Save          *ActionCall  `json:"save,omitempty"`
	RepeatOnClose bool         `json:"repeat_on_close,omitempty"`
	RepeatFields  []string     `json:"repeat_fields,omitempty"`
}

type TableSort struct {
	Column     int    `json:"column"`
	Key        string `json:"key"`
	Descending bool   `json:"descending,omitempty"`
	Default    bool   `json:"default,omitempty"`
}

type TableToggle struct {
	Column    int    `json:"column"`
	Value     string `json:"value"`
	Label     string `json:"label"`
	DefaultOn bool   `json:"default_on,omitempty"`
}

type GuestRef struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
}

type ActionCall struct {
	Action string            `json:"action"`
	Values map[string]string `json:"values,omitempty"`
}

type FormField struct {
	ID           string            `json:"id"`
	Label        string            `json:"label"`
	Value        string            `json:"value"`
	Choices      []string          `json:"choices,omitempty"`
	Password     bool              `json:"password,omitempty"`
	Multiline    bool              `json:"multiline,omitempty"`
	Checkbox     bool              `json:"checkbox,omitempty"`
	FillField    string            `json:"fill_field,omitempty"`
	FillValues   map[string]string `json:"fill_values,omitempty"`
	SubmitChoice string            `json:"submit_choice,omitempty"`
}

type ProfileConnection struct {
	Address     string `json:"address"`
	User        string `json:"user"`
	Realm       string `json:"realm"`
	TokenID     string `json:"token_id,omitempty"`
	Password    string `json:"password,omitempty"`
	TokenSecret string `json:"token_secret,omitempty"`
	Insecure    bool   `json:"insecure,omitempty"`
}

type LocalTerminalRequest struct {
	Executable string            `json:"executable"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	TimeoutMS  int64             `json:"timeout_ms"`
}

type LocalTerminalResult struct {
	ExitCode int    `json:"exit_code"`
	Failure  string `json:"failure,omitempty"`
}

type InventoryTarget struct {
	Profile string `json:"source_profile,omitempty"`
	Node    string `json:"node"`
	Type    string `json:"guest_type,omitempty"`
	ID      int    `json:"guest_id,omitempty"`
}

type InventoryScriptRequest struct {
	Targets     []InventoryTarget `json:"targets"`
	Script      string            `json:"script"`
	Parallelism int               `json:"parallelism"`
	TimeoutMS   int64             `json:"timeout_ms"`
	Elevated    bool              `json:"elevated,omitempty"`
	GuestSSH    bool              `json:"guest_ssh,omitempty"`
}

type InventoryScriptResult struct {
	Transport   string `json:"transport,omitempty"`
	Output      string `json:"output,omitempty"`
	Error       string `json:"error,omitempty"`
	Unsupported bool   `json:"unsupported,omitempty"`
}

type CLIRequest struct {
	Target   *CLITarget          `json:"target,omitempty"`
	Command  string              `json:"command"`
	Args     []string            `json:"args,omitempty"`
	Complete bool                `json:"complete,omitempty"`
	Flags    map[string][]string `json:"flags,omitempty"`
	Prefix   string              `json:"prefix,omitempty"`
}

type CLITarget struct {
	Node          string          `json:"node"`
	Host          string          `json:"host"`
	SSHUser       string          `json:"ssh_user"`
	GuestID       int             `json:"guest_id,omitempty"`
	GuestName     string          `json:"guest_name,omitempty"`
	GuestType     string          `json:"guest_type,omitempty"`
	Guest         json.RawMessage `json:"guest,omitempty"`
	Profile       string          `json:"profile"`
	LegacyProfile string          `json:"legacy_profile,omitempty"`
}

type CLIResult struct {
	Failure    string          `json:"failure,omitempty"`
	JSON       json.RawMessage `json:"json,omitempty"`
	Columns    []string        `json:"columns,omitempty"`
	Rows       [][]string      `json:"rows,omitempty"`
	Message    string          `json:"message,omitempty"`
	Candidates []string        `json:"candidates,omitempty"`
}

type CLISSHResult struct {
	ExitCode      int             `json:"exit_code"`
	Failure       string          `json:"failure,omitempty"`
	CreatedGuests json.RawMessage `json:"created_guests,omitempty"`
	Warnings      []string        `json:"warnings,omitempty"`
}

type StackRequest struct {
	ValidateOnly bool              `json:"validate_only,omitempty"`
	Guest        *StackGuest       `json:"guest,omitempty"`
	Reference    string            `json:"reference"`
	Prepared     json.RawMessage   `json:"prepared,omitempty"`
	SSHUser      string            `json:"ssh_user,omitempty"`
	Overrides    map[string]string `json:"overrides,omitempty"`
	HostDefaults bool              `json:"host_defaults,omitempty"`
}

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

type StackResult struct {
	Prepared json.RawMessage `json:"prepared,omitempty"`
	Command  string          `json:"command,omitempty"`
}

func PlainText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
