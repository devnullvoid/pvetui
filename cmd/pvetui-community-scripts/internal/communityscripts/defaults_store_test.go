package communityscripts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultsEditorStore(t *testing.T) {
	dir := t.TempDir()
	const legacy = "vlan: 10"
	migrated, err := LoadProfileDefaultsAt(dir, "one", legacy)
	require.NoError(t, err)
	require.Equal(t, 10, migrated.VLAN)

	_, err = ParseDefaultsForm(`{"vlan":"4095"}`)
	require.ErrorContains(t, err, "VLAN")
	next, err := ParseDefaultsForm(`{"vlan":"30","ssh":"Disabled","ipv6":"none"}`)
	require.NoError(t, err)
	require.NoError(t, SaveProfileDefaultsAt(dir, "one", next))
	got, err := LoadProfileDefaultsAt(dir, "one", legacy)
	require.NoError(t, err)
	require.Equal(t, next, got)
	other, err := LoadProfileDefaultsAt(dir, "two", "vlan: 20")
	require.NoError(t, err)
	require.Equal(t, 20, other.VLAN)

	require.NoError(t, SaveProfileDefaultsAt(dir, "one", ProfileDefaults{}))
	got, err = LoadProfileDefaultsAt(dir, "one", legacy)
	require.NoError(t, err)
	require.Empty(t, got)
}
