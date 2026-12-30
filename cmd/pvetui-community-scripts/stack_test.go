package main

import (
	"encoding/json"
	"testing"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/stretchr/testify/require"
)

func TestStackInstallerPreparesUnattendedCommand(t *testing.T) {
	script, err := communityscripts.ParseRepositoryScript("ct/alpine.sh")
	require.NoError(t, err)
	data, err := json.Marshal(script)
	require.NoError(t, err)
	request := extensions.StackRequest{Reference: "alpine", Prepared: data, SSHUser: "root",
		Overrides: map[string]string{"var_ctid": "2125", "var_tags": "pending-test"}}
	result, err := prepareStackInstaller(request)
	require.NoError(t, err)
	require.Contains(t, result.Command, "var_ctid")
	require.Contains(t, result.Command, "pending-test")
	request.Reference = "other"
	_, err = prepareStackInstaller(request)
	require.ErrorContains(t, err, "not a supported unprivileged LXC installer")
}
