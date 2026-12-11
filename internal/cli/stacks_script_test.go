package cli

import (
	"testing"

	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/internal/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
	"github.com/stretchr/testify/require"
)

func TestStackScriptIdentity(t *testing.T) {
	m := stacks.Manifest{ImageStorage: "local", RootStorage: "local-lvm"}
	a := stacks.Action{Service: "os", VMID: 2125, Hostname: "demo-os"}
	m.Services = map[string]stacks.Service{"os": {ScriptVars: map[string]string{"var_ssh": "yes"}}}
	require.NoError(t, validateStackScriptVars(m.Services["os"].ScriptVars))
	require.ErrorContains(t, validateStackScriptVars(map[string]string{"var_ctid": "123"}), "reserved")
	const pending = "pvetui-pending-test"
	env := make(map[string]string)
	for _, option := range stackScriptEnv(m, a, pending) {
		require.NoError(t, core.ValidateEnvOverride(option))
		env[option.Name] = option.Value
	}
	require.Equal(t, "2125", env["var_ctid"])
	require.Equal(t, a.Hostname, env["var_hostname"])
	require.Equal(t, pending, env["var_tags"])
	require.Equal(t, "yes", env["var_ssh"])
	cfg := api.LXCVolumeConfig{Digest: "digest", Hostname: a.Hostname, Unprivileged: true,
		RootFS: "local-lvm:vm-2125-disk-0,size=1G", Tags: "community-script;" + pending}
	require.True(t, matchesStackScriptGuest(cfg, a.Hostname, pending, m.RootStorage))
	require.False(t, matchesStackScriptGuest(cfg, a.Hostname, pending+"-wrong", m.RootStorage))
	require.False(t, matchesStackScriptGuest(cfg, "other-host", pending, m.RootStorage))
	cfg.Tags += ";pvetui-stack-other"
	require.False(t, matchesStackScriptGuest(cfg, a.Hostname, pending, m.RootStorage))
}
