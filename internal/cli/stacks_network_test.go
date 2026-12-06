package cli

import "testing"

func TestMatchesStackNetwork(t *testing.T) {
	const want = "name=eth0,bridge=vmbr0,ip=192.0.2.10/24,tag=42,gw=192.0.2.1"
	if !matchesStackNetwork(want, "name=eth0,ip=192.0.2.10/24,gw=192.0.2.1,tag=42,bridge=vmbr0,type=veth") {
		t.Fatal("equivalent network properties did not match")
	}
	if matchesStackNetwork(want, "name=eth0,bridge=vmbr0,ip=192.0.2.10/24,tag=43,gw=192.0.2.1") ||
		matchesStackNetwork(want, "") {
		t.Fatal("network drift was not detected")
	}
}
