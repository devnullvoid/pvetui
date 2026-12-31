package ansible

// CommunityProxmoxConfig holds options for the community.proxmox.proxmox
// dynamic inventory plugin. Authentication defaults to the active pvetui
// profile and is passed through environment variables.
type CommunityProxmoxConfig struct {
	URL                         string              `yaml:"url,omitempty"`
	User                        string              `yaml:"user,omitempty"`
	TokenID                     string              `yaml:"token_id,omitempty"`
	ValidateCerts               *bool               `yaml:"validate_certs,omitempty"`
	WantFacts                   bool                `yaml:"want_facts,omitempty"`
	WantPostFilterFacts         bool                `yaml:"want_post_filter_facts,omitempty"`
	WantProxmoxNodesAnsibleHost *bool               `yaml:"want_proxmox_nodes_ansible_host,omitempty"`
	ExcludeNodes                bool                `yaml:"exclude_nodes,omitempty"`
	Filters                     []string            `yaml:"filters,omitempty"`
	Compose                     map[string]string   `yaml:"compose,omitempty"`
	Groups                      map[string]string   `yaml:"groups,omitempty"`
	KeyedGroups                 []map[string]string `yaml:"keyed_groups,omitempty"`
}

// BootstrapConfig holds bootstrap access workflow settings for ansible.
type BootstrapConfig struct {
	Enabled              bool   `yaml:"enabled,omitempty"`
	Username             string `yaml:"username,omitempty"`
	UID                  int    `yaml:"uid,omitempty"`
	Shell                string `yaml:"shell,omitempty"`
	CreateHome           bool   `yaml:"create_home,omitempty"`
	ExcludeWindowsGuests bool   `yaml:"exclude_windows_guests,omitempty"`
	SSHPublicKeyFile     string `yaml:"ssh_public_key_file,omitempty"`
	InstallAuthorizedKey bool   `yaml:"install_authorized_key,omitempty"`
	SetPassword          bool   `yaml:"set_password,omitempty"`
	Password             string `yaml:"password,omitempty"`
	GrantSudoNOPASSWD    bool   `yaml:"grant_sudo_nopasswd,omitempty"`
	SudoersFileMode      string `yaml:"sudoers_file_mode,omitempty"`
	DryRunDefault        bool   `yaml:"dry_run_default,omitempty"`
	Parallelism          int    `yaml:"parallelism,omitempty"`
	Timeout              string `yaml:"timeout,omitempty"`
	FailFast             bool   `yaml:"fail_fast,omitempty"`
}
