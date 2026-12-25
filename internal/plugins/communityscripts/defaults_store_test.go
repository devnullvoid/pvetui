package communityscripts

import (
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/stretchr/testify/require"
)

func TestDefaultsEditorStore(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	cfg := &config.Config{ActiveProfile: "one", Profiles: map[string]config.ProfileConfig{
		"one": {CommunityScriptDefaults: config.CommunityScriptDefaults{VLAN: 10}},
		"two": {CommunityScriptDefaults: config.CommunityScriptDefaults{VLAN: 20}},
	}}
	migrated, err := LoadProfileDefaults(cfg, "")
	require.NoError(t, err)
	require.Equal(t, 10, migrated.VLAN)

	_, err = ParseDefaultsForm(`{"vlan":"4095"}`)
	require.ErrorContains(t, err, "VLAN")
	next, err := ParseDefaultsForm(`{"vlan":"30","ssh":"Disabled","ipv6":"none"}`)
	require.NoError(t, err)
	require.NoError(t, SaveProfileDefaults("one", next))
	got, err := LoadProfileDefaults(cfg, "one")
	require.NoError(t, err)
	require.Equal(t, next, got)
	other, err := LoadProfileDefaults(cfg, "two")
	require.NoError(t, err)
	require.Equal(t, 20, other.VLAN)

	require.NoError(t, SaveProfileDefaults("one", config.CommunityScriptDefaults{}))
	got, err = LoadProfileDefaults(cfg, "one")
	require.NoError(t, err)
	require.Empty(t, got)
}
