package communityscripts

// ProfileDefaults configures new LXC installs for one connection profile.
type ProfileDefaults struct {
	VLAN             int    `yaml:"vlan,omitempty"`
	Bridge           string `yaml:"bridge,omitempty"`
	IPv4             string `yaml:"ipv4,omitempty"`
	IPv6             string `yaml:"ipv6,omitempty"`
	DNSServers       string `yaml:"dns_servers,omitempty"`
	SearchDomain     string `yaml:"search_domain,omitempty"`
	SSH              *bool  `yaml:"ssh,omitempty"`
	SSHPublicKeyFile string `yaml:"ssh_public_key_file,omitempty"`
	TemplateStorage  string `yaml:"template_storage,omitempty"`
	ContainerStorage string `yaml:"container_storage,omitempty"`
}
