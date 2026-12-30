package plugins

import (
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/stretchr/testify/require"
)

func TestFirstPartyPluginsRequireInstalledPackages(t *testing.T) {
	for _, id := range []string{"ansible", "command-runner", "community-scripts", "guest-insights"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			cfg := &config.Config{}
			manifest := extensions.Manifest{ID: id, Name: "External " + id}
			instances, missing, catalog := WithInstalled(cfg, []extensions.Manifest{manifest})
			require.Empty(t, instances)
			require.Empty(t, missing)
			require.Len(t, catalog, 1)

			cfg.Plugins.Enabled = []string{id, id}
			instances, missing, _ = WithInstalled(cfg, []extensions.Manifest{manifest})
			require.Empty(t, missing)
			require.Len(t, instances, 1)
			require.Equal(t, manifest.Name, instances[0].Name())

			instances, missing, catalog = WithInstalled(cfg, nil)
			require.Empty(t, instances)
			require.Empty(t, catalog)
			require.Equal(t, []string{id}, missing)
		})
	}
}
