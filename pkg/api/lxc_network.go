package api

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// LXCNetworkOptions configures IPv4 on the guest's primary interface.
// Its zero value requests untagged DHCP.
type LXCNetworkOptions struct {
	VLAN    int    `yaml:"vlan,omitempty" json:"vlan,omitempty"`
	IPv4    string `yaml:"ipv4,omitempty" json:"ipv4,omitempty"`
	Gateway string `yaml:"gateway,omitempty" json:"gateway,omitempty"`
}

// Validate checks the requested VLAN, IPv4 CIDR and optional gateway.
func (n LXCNetworkOptions) Validate() error {
	if n.VLAN < 0 || n.VLAN > 4094 {
		return fmt.Errorf("vlan must be 1-4094 or omitted for untagged networking")
	}
	if n.IPv4 == "" || n.IPv4 == "dhcp" {
		if n.Gateway != "" {
			return fmt.Errorf("gateway requires static ipv4")
		}
		return nil
	}
	prefix, err := netip.ParsePrefix(n.IPv4)
	if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsGlobalUnicast() {
		return fmt.Errorf("ipv4 must be dhcp or a unicast IPv4 address in CIDR notation")
	}
	if n.Gateway != "" {
		gateway, err := netip.ParseAddr(n.Gateway)
		if err != nil || !gateway.Is4() || !gateway.IsGlobalUnicast() || gateway == prefix.Addr() {
			return fmt.Errorf("gateway must be a unicast IPv4 address distinct from the guest address")
		}
	}
	return nil
}

// Net0 builds the validated Proxmox primary interface property string.
func (n LXCNetworkOptions) Net0(bridge string) (string, error) {
	if err := n.Validate(); err != nil {
		return "", err
	}
	bridge = strings.TrimSpace(bridge)
	if bridge == "" {
		bridge = "vmbr0"
	}
	if strings.ContainsAny(bridge, ",= \t\r\n") {
		return "", fmt.Errorf("invalid bridge name")
	}
	ip := n.IPv4
	if ip == "" {
		ip = "dhcp"
	}
	fields := []string{"name=eth0", "bridge=" + bridge, "ip=" + ip}
	if n.VLAN != 0 {
		fields = append(fields, "tag="+strconv.Itoa(n.VLAN))
	}
	if n.Gateway != "" {
		fields = append(fields, "gw="+n.Gateway)
	}
	return strings.Join(fields, ","), nil
}
