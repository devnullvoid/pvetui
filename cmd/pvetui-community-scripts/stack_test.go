package main

import (
	"encoding/json"
	"testing"

	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/stretchr/testify/require"
)

func TestStackInstallerPreparesUnattendedCommand(t *testing.T) {
	script, err := communityscripts.ParseRepositoryScript("ct/alpine.sh")
	require.NoError(t, err)
	data, err := json.Marshal(script)
	require.NoError(t, err)
	request := extensions.StackRequest{Reference: "alpine", Prepared: data, SSHUser: "root",
		Guest: &extensions.StackGuest{VMID: 2125, Hostname: "demo", PendingTag: "pending-test", RootStorage: "local-lvm", ImageStorage: "local"}}
	result, err := prepareStackInstaller(request)
	require.NoError(t, err)
	require.Contains(t, result.Command, "var_ctid")
	require.Contains(t, result.Command, "pending-test")
	request.Overrides = map[string]string{"var_ctid": "999"}
	_, err = prepareStackInstaller(request)
	require.ErrorContains(t, err, "reserved")
	request.Overrides = nil
	request.Reference = "other"
	_, err = prepareStackInstaller(request)
	require.ErrorContains(t, err, "not a supported unprivileged LXC installer")
}
