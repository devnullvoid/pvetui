package api

import "testing"

func TestLXCNetworkNet0(t *testing.T) {
	tests := []struct {
		name, bridge, want string
		options            LXCNetworkOptions
	}{
		{name: "default", want: "name=eth0,bridge=vmbr0,ip=dhcp"},
		{name: "tagged DHCP", bridge: "vmbr1", options: LXCNetworkOptions{VLAN: 10},
			want: "name=eth0,bridge=vmbr1,ip=dhcp,tag=10"},
		{name: "static", options: LXCNetworkOptions{VLAN: 42, IPv4: "192.0.2.10/24", Gateway: "192.0.2.1"},
			want: "name=eth0,bridge=vmbr0,ip=192.0.2.10/24,tag=42,gw=192.0.2.1"},
		{name: "bad VLAN", options: LXCNetworkOptions{VLAN: 4095}},
		{name: "missing prefix", options: LXCNetworkOptions{IPv4: "192.0.2.10"}},
		{name: "IPv6", options: LXCNetworkOptions{IPv4: "2001:db8::1/64"}},
		{name: "DHCP gateway", options: LXCNetworkOptions{Gateway: "192.0.2.1"}},
		{name: "bad gateway", options: LXCNetworkOptions{IPv4: "192.0.2.10/24", Gateway: "192.0.2.1/24"}},
		{name: "extra property", bridge: "vmbr0,tag=20"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.options.Net0(tt.bridge)
			if (tt.want == "") != (err != nil) || got != tt.want {
				t.Fatalf("Net0 = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
