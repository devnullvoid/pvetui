package communityscripts

import (
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/devnullvoid/pvetui/internal/config"
)

// PluginID identifies the Community Scripts plugin in configuration.
const PluginID = "community-scripts"

// Enabled reports whether Community Scripts is enabled in the configuration.
func Enabled(cfg *config.Config) bool {
	return cfg != nil && slices.Contains(cfg.Plugins.Enabled, PluginID)
}

// ProfileInstallEnv adds profile defaults not replaced by explicit installer overrides.
func ProfileInstallEnv(defaults config.CommunityScriptDefaults, overrides []EnvOverride) ([]EnvOverride, bool, error) {
	explicit := make(map[string]bool, len(overrides))
	for _, override := range overrides {
		name := override.Name
		if name == "var_ssh_authorized_keys" {
			name = "var_ssh_authorized_key"
		}
		explicit[name] = true
	}
	var env []EnvOverride
	add := func(name, value string) {
		if value != "" && !explicit[name] {
			env = append(env, EnvOverride{Name: name, Value: value})
		}
	}
	if defaults.VLAN != 0 && !explicit["var_vlan"] {
		if defaults.VLAN < 1 || defaults.VLAN > 4094 {
			return nil, false, fmt.Errorf("community script profile VLAN must be between 1 and 4094")
		}
		add("var_vlan", strconv.Itoa(defaults.VLAN))
	}
	if defaults.IPv4 != "" && defaults.IPv4 != "dhcp" && !explicit["var_net"] {
		return nil, false, fmt.Errorf("community script profile IPv4 mode must be dhcp or unset")
	}
	if !explicit["var_ipv6_method"] && !slices.Contains([]string{"", "auto", "dhcp", "none"}, defaults.IPv6) {
		return nil, false, fmt.Errorf("community script profile IPv6 mode must be auto, dhcp, none, or unset")
	}
	if defaults.DNSServers != "" && !explicit["var_ns"] {
		servers := strings.Fields(strings.ReplaceAll(defaults.DNSServers, ",", " "))
		if len(servers) == 0 {
			return nil, false, fmt.Errorf("community script profile DNS servers must contain IP addresses")
		}
		for _, server := range servers {
			addr, err := netip.ParseAddr(server)
			if err != nil || addr.Zone() != "" {
				return nil, false, fmt.Errorf("community script profile DNS servers must contain IP addresses")
			}
		}
	}
	add("var_brg", defaults.Bridge)
	add("var_net", defaults.IPv4)
	add("var_ipv6_method", defaults.IPv6)
	add("var_ns", defaults.DNSServers)
	add("var_searchdomain", defaults.SearchDomain)
	if defaults.SSH != nil {
		value := "no"
		if *defaults.SSH {
			value = "yes"
		}
		add("var_ssh", value)
	}
	if defaults.SSHPublicKeyFile != "" && !explicit["var_ssh_authorized_key"] {
		path := config.ExpandHomePath(defaults.SSHPublicKeyFile)
		if !strings.HasSuffix(path, ".pub") {
			return nil, false, fmt.Errorf("community script SSH public key file must end in .pub")
		}
		data, err := os.ReadFile(path) //nolint:gosec // The local profile explicitly selects this public key file.
		if err != nil {
			return nil, false, fmt.Errorf("read community script SSH public key: %w", err)
		}
		key, _, options, rest, err := ssh.ParseAuthorizedKey(data)
		if err != nil || len(options) != 0 || len(strings.TrimSpace(string(rest))) != 0 {
			return nil, false, fmt.Errorf("community script SSH public key file must contain one plain public key")
		}
		add("var_ssh_authorized_key", strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))))
	}
	add("var_template_storage", defaults.TemplateStorage)
	add("var_container_storage", defaults.ContainerStorage)
	for _, override := range env {
		if err := ValidateEnvOverride(override); err != nil {
			return nil, false, err
		}
	}
	return append(env, overrides...), defaults != (config.CommunityScriptDefaults{}), nil
}
