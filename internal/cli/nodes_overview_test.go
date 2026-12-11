package cli

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestNodeOverviewCountsAndSort(t *testing.T) {
	more, less := int64(9), int64(1)
	busy, idle := 0.7, 0.0
	rows := buildNodeOverview("west", []api.NodeVitals{
		{Name: "a", Online: true, MemoryFreeBytes: &more, CPUUsage: &busy},
		{Name: "b", Online: true, MemoryFreeBytes: &less, CPUUsage: &idle},
		{Name: "c", Online: true},
		{Name: "offline"},
	}, []*api.VM{
		{Node: "a", Type: api.VMTypeQemu, Status: api.VMStatusRunning},
		{Node: "a", Type: api.VMTypeLXC, Status: api.VMStatusStopped},
		{Node: "b", Type: api.VMTypeLXC, Template: true},
	}, true)
	require.Equal(t, &overviewGuestCount{Running: 1, Total: 1}, rows[0].VMs)
	require.Equal(t, &overviewGuestCount{Total: 1}, rows[0].LXCs)
	require.Equal(t, &overviewGuestCount{}, rows[1].LXCs)
	unknown := buildNodeOverview("east", []api.NodeVitals{{Name: "a", Online: true}}, nil, false)
	require.Nil(t, unknown[0].VMs)
	require.Nil(t, unknown[0].LXCs)
	rows = append(rows, unknown...)
	for order, want := range map[string]string{"ram": "a", "cpu": "b", "guests": "b"} {
		sortNodeOverview(rows, order)
		require.Equal(t, want, rows[0].Name, order)
		unknownIndex := 2
		if order == "guests" {
			unknownIndex = 3
		}
		require.Equal(t, "east", rows[unknownIndex].SourceProfile, order)
		require.Equal(t, "offline", rows[4].Name, order)
	}
}
