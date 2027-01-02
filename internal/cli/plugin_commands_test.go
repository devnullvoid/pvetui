package cli

import (
	"testing"

	"github.com/devnullvoid/pvetui/pkg/api"
	"github.com/stretchr/testify/require"
)

func TestDetectCreatedGuests(t *testing.T) {
	before := []*api.VM{
		{ID: 100, Name: "old", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
		{ID: 102, Name: "existing-duplicate-id", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
	}
	after := []*api.VM{
		{ID: 100, Name: "old", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
		{ID: 102, Name: "existing-duplicate-id", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
		{ID: 102, Name: "prometheus", Node: "pve02", Type: api.VMTypeLXC, Status: api.VMStatusRunning, SourceProfile: "pve02"},
		{ID: 103, Name: "other-node", Node: "pve03", Type: api.VMTypeLXC, SourceProfile: "pve03"},
	}

	created := detectCreatedGuests(before, after, "pve02")
	require.Len(t, created, 1)
	require.Equal(t, 102, created[0].ID)
	require.Equal(t, "prometheus", created[0].Name)
}
