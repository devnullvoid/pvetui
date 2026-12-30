package communityscripts

import (
	"testing"
)

func TestLXCUpdateTargetAndCommand(t *testing.T) {
	if !CanUpdateLXC(101, "lxc", "running", "other;community-script", false) ||
		CanUpdateLXC(101, "lxc", "running", "other;fake-community-script", false) ||
		CanUpdateLXC(101, "lxc", "running", "community-script", true) ||
		CanUpdateLXC(101, "lxc", "stopped", "community-script", false) ||
		CanUpdateLXC(101, "qemu", "running", "community-script", false) {
		t.Fatal("invalid LXC update eligibility")
	}
}
