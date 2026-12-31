package ansible

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildDirectBootstrapScriptIncludesUID(t *testing.T) {
	t.Parallel()

	script, err := BuildDirectBootstrapScript(BootstrapConfig{
		Username:        "ansible",
		UID:             1001,
		Shell:           "/bin/bash",
		CreateHome:      true,
		SudoersFileMode: "0440",
	}, "", false)

	require.NoError(t, err)
	require.Contains(t, script, "BOOTSTRAP_UID='1001'")
	require.Contains(t, script, `useradd -m -u "$BOOTSTRAP_UID" -s "$BOOTSTRAP_SHELL" "$BOOTSTRAP_USER"`)
	require.Contains(t, script, `usermod -u "$BOOTSTRAP_UID" "$BOOTSTRAP_USER"`)
}

func TestBuildDirectBootstrapScriptOmitsUIDWhenUnset(t *testing.T) {
	t.Parallel()

	script, err := BuildDirectBootstrapScript(BootstrapConfig{
		Username:        "ansible",
		Shell:           "/bin/bash",
		CreateHome:      true,
		SudoersFileMode: "0440",
	}, "", false)

	require.NoError(t, err)
	require.Contains(t, script, "BOOTSTRAP_UID=''")
	require.False(t, strings.Contains(script, "BOOTSTRAP_UID='0'"))
}
