package communityscripts

import (
	"strings"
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
	if got := lxcUpdateCommand("root", 101); !strings.HasPrefix(got, "pct exec 101 --keep-env 0 -- /bin/sh -c ") || !strings.Contains(got, "test -t 0") || !strings.Contains(got, "exec /usr/bin/update") {
		t.Fatalf("unexpected root update command: %s", got)
	}
	if got := lxcUpdateCommand("admin", 101); got != "sudo "+lxcUpdateCommand("root", 101) {
		t.Fatalf("unexpected non-root update command: %s", got)
	}
}
