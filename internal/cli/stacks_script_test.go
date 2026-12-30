package cli

import (
	"testing"

	"github.com/devnullvoid/pvetui/internal/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
	"github.com/stretchr/testify/require"
)

func TestStackScriptIdentity(t *testing.T) {
	a := stacks.Action{Service: "os", VMID: 2125, Hostname: "demo-os"}
	const pending = "pvetui-pending-test"
	cfg := api.LXCVolumeConfig{Digest: "digest", Hostname: a.Hostname, Unprivileged: true,
		RootFS: "local-lvm:vm-2125-disk-0,size=1G", Tags: "community-script;" + pending}
	require.True(t, matchesStackScriptGuest(cfg, a.Hostname, pending, "local-lvm"))
	require.False(t, matchesStackScriptGuest(cfg, a.Hostname, pending+"-wrong", "local-lvm"))
	require.False(t, matchesStackScriptGuest(cfg, "other-host", pending, "local-lvm"))
	cfg.Tags += ";pvetui-stack-other"
	require.False(t, matchesStackScriptGuest(cfg, a.Hostname, pending, "local-lvm"))
}
