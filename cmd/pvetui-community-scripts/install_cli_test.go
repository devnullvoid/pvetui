package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/stretchr/testify/require"
)

func TestCLIInstallerPreservesRemoteFailure(t *testing.T) {
	var wire bytes.Buffer
	reply := strings.NewReader(`{"type":"host_response","id":"install","result":{"exit_code":42,"failure":"exit status 42"}}`)
	result, err := executeInstallerCLI(json.NewDecoder(reply), json.NewEncoder(&wire),
		&extensions.CLITarget{Node: "node", SSHUser: "root"}, communityscripts.ScriptOutput{Slug: "test"},
		nil, "true", true)
	require.NoError(t, err)
	require.Contains(t, wire.String(), `"operation":"cli.ssh"`)
	require.Contains(t, wire.String(), `"unattended":true`)
	require.Contains(t, string(result.JSON), `"exit_code":42`)
	require.Contains(t, result.Failure, "exit status 42")
}
