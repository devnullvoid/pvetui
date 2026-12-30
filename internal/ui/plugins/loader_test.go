package plugins

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/plugins/ansible"
)

func TestEnabledFromConfig_Default(t *testing.T) {
	cfg := &config.Config{}
	cfg.SetDefaults()

	plugins, missing := EnabledFromConfig(cfg)

	require.Empty(t, missing)
	require.Empty(t, plugins)
}

func TestEnabledFromConfig_CustomList(t *testing.T) {
	cfg := &config.Config{}
	cfg.SetDefaults()

	cfg.Plugins.Enabled = []string{"unknown", ansible.PluginID, ansible.PluginID}

	plugins, missing := EnabledFromConfig(cfg)

	require.Equal(t, []string{"unknown"}, missing)
	require.Len(t, plugins, 1)
	require.Equal(t, ansible.PluginID, plugins[0].ID())
}

func TestAvailableIDs(t *testing.T) {
	ids := AvailableIDs()
	require.Contains(t, ids, ansible.PluginID)
	require.NotContains(t, ids, "community-scripts")
	require.NotContains(t, ids, "guest-insights")
}

func TestAvailableMetadata(t *testing.T) {
	infos := AvailableMetadata()
	require.NotEmpty(t, infos)

	var prevName string
	var foundAnsible bool

	for _, info := range infos {
		require.NotEmpty(t, info.ID)
		require.NotEmpty(t, info.Name)
		require.NotEmpty(t, info.Description)

		if prevName != "" {
			require.LessOrEqual(t, prevName, info.Name)
		}

		if info.ID == ansible.PluginID {
			foundAnsible = true
		}

		prevName = info.Name
	}

	require.True(t, foundAnsible)
}

func TestCommandRunnerRequiresExternalPackage(t *testing.T) {
	cfg := &config.Config{}
	cfg.Plugins.Enabled = []string{"command-runner"}
	plugins, missing, catalog := WithInstalled(cfg, []extensions.Manifest{{ID: "command-runner", Name: "Installed runner"}})
	require.Empty(t, missing)
	require.Len(t, plugins, 1)
	require.Equal(t, "Installed runner", plugins[0].Name())
	count := 0
	for _, info := range catalog {
		if info.ID == "command-runner" {
			count++
			require.Equal(t, "Installed runner", info.Name)
		}
	}
	require.Equal(t, 1, count)

	plugins, missing, _ = WithInstalled(cfg, nil)
	require.Empty(t, plugins)
	require.Equal(t, []string{"command-runner"}, missing)
}

func TestCommunityScriptsRequiresExternalPackage(t *testing.T) {
	cfg := &config.Config{}
	cfg.Plugins.Enabled = []string{"community-scripts"}
	plugins, missing, catalog := WithInstalled(cfg, []extensions.Manifest{{ID: "community-scripts", Name: "Installed Community Scripts"}})
	require.Empty(t, missing)
	require.Len(t, plugins, 1)
	require.Equal(t, "Installed Community Scripts", plugins[0].Name())
	count := 0
	for _, info := range catalog {
		if info.ID == "community-scripts" {
			count++
			require.Equal(t, "Installed Community Scripts", info.Name)
		}
	}
	require.Equal(t, 1, count)

	plugins, missing, _ = WithInstalled(cfg, nil)
	require.Empty(t, plugins)
	require.Equal(t, []string{"community-scripts"}, missing)
}
