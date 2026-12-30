package plugins

import (
	"path/filepath"
	"sort"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/components"
)

// Info describes an installed package's identity and user-facing metadata.
type Info struct {
	ID          string
	Name        string
	Description string
}

// WithInstalled loads enabled external packages and returns the installed catalog.
func WithInstalled(cfg *config.Config, manifests []extensions.Manifest) ([]components.Plugin, []string, []Info) {
	installed := make(map[string]components.Plugin, len(manifests))
	metadata := make([]Info, 0, len(manifests))
	for _, manifest := range manifests {
		instance := components.NewExternalPlugin(manifest, filepath.Join(extensions.Directory(), manifest.ID))
		installed[manifest.ID] = instance
		metadata = append(metadata, Info{ID: manifest.ID, Name: instance.Name(), Description: instance.Description()})
	}
	sort.Slice(metadata, func(i, j int) bool { return metadata[i].Name < metadata[j].Name })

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
	return instances, missing, metadata
}
