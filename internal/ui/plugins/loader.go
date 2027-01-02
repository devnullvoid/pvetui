package plugins

import (
	"path/filepath"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/components"
)

// WithInstalled loads enabled external packages and reports unavailable IDs.
func WithInstalled(cfg *config.Config, manifests []extensions.Manifest) ([]components.Plugin, []string) {
	installed := make(map[string]components.Plugin, len(manifests))
	for _, manifest := range manifests {
		installed[manifest.ID] = components.NewExternalPlugin(manifest, filepath.Join(extensions.Directory(), manifest.ID))
	}

	instances := make([]components.Plugin, 0, len(cfg.Plugins.Enabled))
	var missing []string
	seen := make(map[string]bool, len(cfg.Plugins.Enabled))
	for _, id := range cfg.Plugins.Enabled {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if instance := installed[id]; instance != nil {
			instances = append(instances, instance)
		} else {
			missing = append(missing, id)
		}
	}
	return instances, missing
}
