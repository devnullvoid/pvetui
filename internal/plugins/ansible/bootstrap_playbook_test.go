package ansible

import (
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/stretchr/testify/require"
)

func TestBuildBootstrapPlaybookIncludesUID(t *testing.T) {
	t.Parallel()

	playbook, err := BuildBootstrapPlaybook(config.AnsibleBootstrapConfig{
		Username:        "ansible",
		UID:             1001,
		Shell:           "/bin/bash",
		CreateHome:      true,
		SudoersFileMode: "0440",
	})

	require.NoError(t, err)
	require.Contains(t, playbook, `bootstrap_uid: "1001"`)
	require.Contains(t, playbook, `uid: "{{ bootstrap_uid if bootstrap_uid | length > 0 else omit }}"`)
}
