package ansible

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestInventoryDefinesHostVarsOnce(t *testing.T) {
	guests := []*api.VM{
		{ID: 100, Name: "web", IP: "192.0.2.20", Node: "pve-a", Type: api.VMTypeQemu, Status: api.VMStatusRunning, Tags: "prod; web-api;prod;192.0.2.20;2001:db8::20;"},
		{ID: 101, Name: "db", IP: "192.0.2.21", Node: "pve-a", Type: api.VMTypeLXC, Tags: "web_api"},
	}
	const web = "guest_100_web"
	const db = "guest_101_db"
	defaults := InventoryDefaults{VMSSHUser: "ansible"}
	ini := BuildInventoryWithFormat(nil, guests, defaults, InventoryFormatINI)
	require.Equal(t, 1, strings.Count(ini.Text, "ansible_host=192.0.2.20"))
	require.Contains(t, ini.Text, "[all]\n"+web+" ansible_host=")
	require.Contains(t, ini.Text, "[tag_prod]\n"+web+"\n\n")
	require.Contains(t, ini.Text, "[tag_web_api]\n"+web+"\n\n")
	require.Contains(t, ini.Text, "[tag__7765625f617069]\n"+db+"\n\n")
	require.Equal(t, "tag_proxmox_helper_scripts", tagGroupName("proxmox-helper-scripts"))
	require.Contains(t, ini.Hosts[0].GroupNames, "tag_prod")
	for _, ip := range []string{"192.0.2.20", "2001:db8::20"} {
		require.NotContains(t, ini.Hosts[0].GroupNames, tagGroupName(ip))
		require.Contains(t, ini.Hosts[0].Vars["pvetui_tags"], ip)
	}

	generated := BuildInventoryWithFormat(nil, guests, defaults, InventoryFormatYAML)
	type hosts map[string]map[string]string
	var doc struct {
		All struct {
			Hosts    hosts
			Children map[string]struct{ Hosts hosts }
		}
	}
	require.NoError(t, yaml.Unmarshal([]byte(generated.Text), &doc))
	require.Equal(t, "192.0.2.20", doc.All.Hosts[web]["ansible_host"])
	for _, group := range []string{"qemu", "running", "tag_prod", "tag_web_api"} {
		require.Equal(t, hosts{web: {}}, doc.All.Children[group].Hosts)
	}
	require.Equal(t, hosts{db: {}}, doc.All.Children["tag__7765625f617069"].Hosts)

	t.Run("Ansible parser", func(t *testing.T) {
		binary, err := exec.LookPath("ansible-inventory")
		if err != nil {
			t.Skip("ansible-inventory is not installed")
		}
		for name, text := range map[string]string{"inventory.ini": ini.Text, "inventory.yml": generated.Text} {
			path := filepath.Join(t.TempDir(), name)
			require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
			// #nosec G204 -- fixed arguments and a test-owned inventory file.
			cmd := exec.CommandContext(t.Context(), binary, "-i", path, "--list", "--limit", "tag_prod")
			out, err := cmd.Output()
			require.NoError(t, err, "%s: %s", name, out)
			var parsed struct {
				Meta struct {
					HostVars map[string]map[string]any `json:"hostvars"`
				} `json:"_meta"`
			}
			require.NoError(t, json.Unmarshal(out, &parsed), "%s: %s", name, out)
			require.Len(t, parsed.Meta.HostVars, 1, name)
			require.Equal(t, "192.0.2.20", parsed.Meta.HostVars[web]["ansible_host"], name)
		}
	})
}

func TestBuildInventory_GeneratesNodeAndGuestGroups(t *testing.T) {
	nodes := []*api.Node{
		{Name: "pve-a", IP: "10.0.0.10", Online: true},
		{Name: "pve-b", IP: "10.0.0.11", Online: false},
	}

	guests := []*api.VM{
		{ID: 100, Name: "web-1", IP: "10.0.10.20", Node: "pve-a", Type: api.VMTypeQemu, Status: api.VMStatusRunning, Tags: "prod;web"},
		{ID: 200, Name: "db 1", IP: "10.0.10.30", Node: "pve-b", Type: api.VMTypeLXC, Status: api.VMStatusStopped},
	}

	result := BuildInventoryWithFormat(nodes, guests, InventoryDefaults{NodeSSHUser: "root", VMSSHUser: "ubuntu"}, InventoryFormatINI)

	require.NotEmpty(t, result.Text)
	require.Len(t, result.Hosts, 4)

	require.Contains(t, result.Text, "[proxmox_nodes]")
	require.Contains(t, result.Text, "[proxmox_guests]")
	require.Contains(t, result.Text, "[qemu]")
	require.Contains(t, result.Text, "[lxc]")
	require.Contains(t, result.Text, "[running]")
	require.Contains(t, result.Text, "[stopped]")
	require.Contains(t, result.Text, "pvetui_tags=\"prod;web\"")
	require.Contains(t, result.Text, "ansible_user=ubuntu")
	require.Contains(t, result.Text, "ansible_user=root")
}

func TestBuildInventoryWithFormat_YAML(t *testing.T) {
	nodes := []*api.Node{{Name: "pve-a", IP: "10.0.0.10", Online: true}}
	guests := []*api.VM{{ID: 100, Name: "web-1", IP: "10.0.10.20", Node: "pve-a", Type: api.VMTypeQemu, Status: api.VMStatusRunning}}

	result := BuildInventoryWithFormat(nodes, guests, InventoryDefaults{
		NodeSSHUser:       "root",
		VMSSHUser:         "ubuntu",
		SSHPrivateKeyFile: "~/.ssh/id_ed25519",
		DefaultPassword:   "secret",
	}, InventoryFormatYAML)

	require.Equal(t, InventoryFormatYAML, result.Format)
	require.Contains(t, result.Text, "all:")
	require.Contains(t, result.Text, "children:")
	require.Contains(t, result.Text, "proxmox_nodes:")
	require.Contains(t, result.Text, "proxmox_guests:")
	require.Contains(t, result.Text, "ansible_ssh_private_key_file")
	require.Contains(t, result.Text, "ansible_password")
}

func TestBuildInventory_DeduplicatesAliases(t *testing.T) {
	guests := []*api.VM{
		{ID: 101, Name: "same-name", IP: "192.168.1.10", Node: "node-1", Type: api.VMTypeQemu, Status: api.VMStatusRunning},
		{ID: 102, Name: "same-name", IP: "192.168.1.11", Node: "node-1", Type: api.VMTypeQemu, Status: api.VMStatusRunning},
	}

	result := BuildInventoryWithFormat(nil, guests, InventoryDefaults{NodeSSHUser: "root", VMSSHUser: "ubuntu"}, InventoryFormatINI)

	require.Len(t, result.Hosts, 2)
	require.NotEqual(t, result.Hosts[0].Alias, result.Hosts[1].Alias)
	require.True(t, strings.HasPrefix(result.Hosts[0].Alias, "guest_"))
	require.True(t, strings.HasPrefix(result.Hosts[1].Alias, "guest_"))
}

func TestBuildInventory_ExcludesTemplates(t *testing.T) {
	guests := []*api.VM{
		{ID: 100, Name: "base-template", IP: "10.0.10.10", Node: "pve-a", Type: api.VMTypeQemu, Status: api.VMStatusStopped, Template: true},
		{ID: 101, Name: "real-vm", IP: "10.0.10.11", Node: "pve-a", Type: api.VMTypeQemu, Status: api.VMStatusRunning},
	}

	result := BuildInventoryWithFormat(nil, guests, InventoryDefaults{NodeSSHUser: "root", VMSSHUser: "ubuntu"}, InventoryFormatINI)

	require.Len(t, result.Hosts, 1)
	require.Equal(t, "guest_101_real_vm", result.Hosts[0].Alias)
	require.NotContains(t, result.Text, "base_template")
}

func TestSanitizeIdentifier(t *testing.T) {
	require.Equal(t, "web_01", sanitizeIdentifier("Web-01"))
	require.Equal(t, "db_server_eu", sanitizeIdentifier("db server@eu"))
	require.Equal(t, "unknown", sanitizeIdentifier("***"))
}

func TestNormalizeInventoryFormat(t *testing.T) {
	require.Equal(t, InventoryFormatYAML, NormalizeInventoryFormat("yaml"))
	require.Equal(t, InventoryFormatINI, NormalizeInventoryFormat("INI"))
	require.Equal(t, InventoryFormatYAML, NormalizeInventoryFormat("unknown"))
}

func TestNormalizeInventoryStyle(t *testing.T) {
	require.Equal(t, InventoryStyleCompact, NormalizeInventoryStyle("compact"))
	require.Equal(t, InventoryStyleExpanded, NormalizeInventoryStyle("EXPANDED"))
	require.Equal(t, InventoryStyleCompact, NormalizeInventoryStyle("unknown"))
}

func TestBuildCommunityProxmoxInventory_UsesEnvForSecrets(t *testing.T) {
	wantNodesHost := false
	result, err := BuildCommunityProxmoxInventory(CommunityProxmoxOptions{
		URL:               "https://pve.example.com:8006",
		User:              "root@pam",
		TokenID:           "pvetui",
		TokenSecret:       "token-secret",
		Password:          "password-secret",
		NodeSSHUser:       "root",
		VMSSHUser:         "ansible",
		SSHPrivateKeyFile: "~/.ssh/id_ed25519",
		DefaultPassword:   "ssh-secret",
		InventoryVars: map[string]string{
			"ansible_python_interpreter": "/usr/bin/python3",
		},
		ValidateCerts:               false,
		WantFacts:                   true,
		WantProxmoxNodesAnsibleHost: &wantNodesHost,
		Compose: map[string]string{
			"ansible_host": "proxmox_ipconfig0.ip | ipaddr('address')",
		},
	})

	require.NoError(t, err)
	require.Equal(t, InventorySourceProxmox, result.Source)
	require.Equal(t, InventoryFormatYAML, result.Format)
	require.Contains(t, result.Text, "plugin: community.proxmox.proxmox")
	require.Contains(t, result.Text, "url: https://pve.example.com:8006")
	require.Contains(t, result.Text, "user: root@pam")
	require.Contains(t, result.Text, "token_id: pvetui")
	require.Contains(t, result.Text, "validate_certs: false")
	require.Contains(t, result.Text, "want_facts: true")
	require.Contains(t, result.Text, "want_proxmox_nodes_ansible_host: false")
	require.Contains(t, result.Text, "compose:")
	require.Contains(t, result.Text, "ansible_user: '\"ansible\" if proxmox_vmid is defined else \"root\"'")
	require.Contains(t, result.Text, "ansible_ssh_private_key_file: '\"~/.ssh/id_ed25519\"'")
	require.Contains(t, result.Text, "ansible_password: '\"ssh-secret\"'")
	require.Contains(t, result.Text, "ansible_python_interpreter: '\"/usr/bin/python3\"'")
	require.NotContains(t, result.Text, "token-secret")
	require.NotContains(t, result.Text, "password-secret")
	require.Equal(t, "token-secret", result.Env["PROXMOX_TOKEN_SECRET"])
	require.Equal(t, "password-secret", result.Env["PROXMOX_PASSWORD"])
}

func TestBuildCommunityProxmoxInventory_UserComposeOverridesDefaultSSHUser(t *testing.T) {
	result, err := BuildCommunityProxmoxInventory(CommunityProxmoxOptions{
		NodeSSHUser: "ansible",
		Compose: map[string]string{
			"ansible_user": "'root'",
		},
	})

	require.NoError(t, err)
	require.Contains(t, result.Text, "ansible_user: '''root'''")
	require.NotContains(t, result.Text, "ansible_user: '\"ansible\"'")
}

func TestNormalizeInventorySource(t *testing.T) {
	require.Equal(t, InventorySourcePvetui, NormalizeInventorySource(""))
	require.Equal(t, InventorySourcePvetui, NormalizeInventorySource("pvetui"))
	require.Equal(t, InventorySourceProxmox, NormalizeInventorySource("COMMUNITY_PROXMOX"))
	require.Equal(t, InventorySourcePvetui, NormalizeInventorySource("unknown"))
}

func TestBuildInventoryWithFormat_CompactYAMLMovesSharedVarsToAllVars(t *testing.T) {
	nodes := []*api.Node{
		{Name: "pve-a", IP: "10.0.0.10", Online: true},
		{Name: "pve-b", IP: "10.0.0.11", Online: true},
	}

	result := BuildInventoryWithFormat(nodes, nil, InventoryDefaults{
		NodeSSHUser:       "ansible",
		VMSSHUser:         "ansible",
		SSHPrivateKeyFile: "~/.ssh/id_ed25519",
		DefaultPassword:   "secret",
		Style:             InventoryStyleCompact,
	}, InventoryFormatYAML)

	require.Contains(t, result.Text, "all:")
	require.Contains(t, result.Text, "ansible_user: ansible")
	require.Contains(t, result.Text, "ansible_ssh_private_key_file: ~/.ssh/id_ed25519")
	require.Contains(t, result.Text, "ansible_password: secret")
	require.NotContains(t, result.Text, "node_pve_a:\n      ansible_user:")
	require.NotContains(t, result.Text, "node_pve_b:\n      ansible_user:")
}

func TestBuildInventoryWithFormat_ExpandedINIDoesNotLiftSharedVars(t *testing.T) {
	nodes := []*api.Node{
		{Name: "pve-a", IP: "10.0.0.10", Online: true},
		{Name: "pve-b", IP: "10.0.0.11", Online: true},
	}

	result := BuildInventoryWithFormat(nodes, nil, InventoryDefaults{
		NodeSSHUser:       "ansible",
		VMSSHUser:         "ansible",
		SSHPrivateKeyFile: "~/.ssh/id_ed25519",
		DefaultPassword:   "secret",
		Style:             InventoryStyleExpanded,
	}, InventoryFormatINI)

	require.Contains(t, result.Text, "[all:vars]")
	require.NotContains(t, result.Text, "\nansible_user=ansible\n")
	require.Contains(t, result.Text, "node_pve_a ansible_host=10.0.0.10 ansible_password=secret")
	require.Contains(t, result.Text, "ansible_ssh_private_key_file=~/.ssh/id_ed25519")
	require.Contains(t, result.Text, "ansible_user=ansible")
}

func TestBuildInventoryWithFormat_CompactAppliesInventoryVarsInAllVars(t *testing.T) {
	nodes := []*api.Node{{Name: "pve-a", IP: "10.0.0.10", Online: true}}

	result := BuildInventoryWithFormat(nodes, nil, InventoryDefaults{
		NodeSSHUser: "ansible",
		VMSSHUser:   "ansible",
		Style:       InventoryStyleCompact,
		InventoryVars: map[string]string{
			"ansible_python_interpreter": "/usr/bin/python3",
		},
	}, InventoryFormatYAML)

	require.Contains(t, result.Text, "ansible_python_interpreter: /usr/bin/python3")
	require.NotContains(t, result.Text, "node_pve_a:\n      ansible_python_interpreter:")
}

func TestBuildInventoryWithFormat_ExpandedRepeatsInventoryVarsPerHost(t *testing.T) {
	nodes := []*api.Node{
		{Name: "pve-a", IP: "10.0.0.10", Online: true},
		{Name: "pve-b", IP: "10.0.0.11", Online: true},
	}

	result := BuildInventoryWithFormat(nodes, nil, InventoryDefaults{
		NodeSSHUser: "ansible",
		VMSSHUser:   "ansible",
		Style:       InventoryStyleExpanded,
		InventoryVars: map[string]string{
			"ansible_python_interpreter": "/usr/bin/python3",
		},
	}, InventoryFormatINI)

	require.NotContains(t, result.Text, "\nansible_python_interpreter=/usr/bin/python3\n")
	require.Contains(t, result.Text, "node_pve_a ansible_host=10.0.0.10 ansible_python_interpreter=/usr/bin/python3")
	require.Contains(t, result.Text, "node_pve_b ansible_host=10.0.0.11 ansible_python_interpreter=/usr/bin/python3")
}
