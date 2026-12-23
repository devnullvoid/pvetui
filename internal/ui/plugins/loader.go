package plugins

import (
	"path/filepath"
	"sort"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/components"
	"github.com/devnullvoid/pvetui/internal/ui/plugins/ansible"
	"github.com/devnullvoid/pvetui/internal/ui/plugins/commandrunner"
	"github.com/devnullvoid/pvetui/internal/ui/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/internal/ui/plugins/guestlist"
)

type factory func() components.Plugin

var registry = map[string]factory{
	ansible.PluginID:          func() components.Plugin { return ansible.New() },
	commandrunner.PluginID:    func() components.Plugin { return commandrunner.New() },
	communityscripts.PluginID: func() components.Plugin { return communityscripts.New() },
	guestlist.PluginID:        func() components.Plugin { return guestlist.New() },
}

var legacyAliases = map[string]string{
	guestlist.LegacyPluginID: guestlist.PluginID,
}

var defaultEnabled = []string{}

// EnabledFromConfig resolves the effective plugin set for the provided configuration.
func EnabledFromConfig(cfg *config.Config) ([]components.Plugin, []string) {
	desired := cfg.Plugins.Enabled
	if desired == nil {
		desired = defaultEnabled
	}

	return resolveWithInstalled(desired, nil)
}

// WithInstalled resolves builtin and installed plugins and returns settings metadata.
func WithInstalled(cfg *config.Config, manifests []extensions.Manifest) ([]components.Plugin, []string, []Info) {
	external := make(map[string]components.Plugin)
	metadata := AvailableMetadata()
	for _, manifest := range manifests {
		_, builtIn := registry[manifest.ID]
		if builtIn && manifest.ID != guestlist.PluginID || extensions.CanonicalID(manifest.ID) != manifest.ID {
			continue
		}
		instance := components.NewExternalPlugin(manifest, filepath.Join(extensions.Directory(), manifest.ID))
		external[manifest.ID] = instance
		if builtIn {
			for i := range metadata {
				if metadata[i].ID == manifest.ID {
					metadata[i] = Info{ID: manifest.ID, Name: instance.Name(), Description: instance.Description()}
					break
				}
			}
		} else {
			metadata = append(metadata, Info{ID: manifest.ID, Name: instance.Name(), Description: instance.Description()})
		}
	}
	sort.Slice(metadata, func(i, j int) bool { return metadata[i].Name < metadata[j].Name })
	instances, missing := resolveWithInstalled(cfg.Plugins.Enabled, external)
	return instances, missing, metadata
}

func resolveWithInstalled(ids []string, external map[string]components.Plugin) ([]components.Plugin, []string) {
	seen := make(map[string]struct{})
	plugins := make([]components.Plugin, 0, len(ids))
	var missing []string

	for _, id := range ids {
		if id == "" {
			continue
		}

		if canonical, ok := legacyAliases[id]; ok {
			id = canonical
		}

		if _, exists := seen[id]; exists {
			continue
		}

		if instance := external[id]; instance != nil {
			plugins = append(plugins, instance)
			seen[id] = struct{}{}
			continue
		}

		factory, ok := registry[id]
		if !ok {
			missing = append(missing, id)
			continue
		}

		plugins = append(plugins, factory())
		seen[id] = struct{}{}
	}

	return plugins, missing
}

// AvailableIDs returns the list of registered plugin identifiers.
func AvailableIDs() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}

	return ids
}

// Info describes a plugin's identity and user-facing metadata.
type Info struct {
	ID          string
	Name        string
	Description string
}

// AvailableMetadata returns metadata for all registered plugins sorted by name.
func AvailableMetadata() []Info {
	infos := make([]Info, 0, len(registry))
	for id, factory := range registry {
		instance := factory()
		infos = append(infos, Info{
			ID:          id,
			Name:        instance.Name(),
			Description: instance.Description(),
		})
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].Name < infos[j].Name
	})

	return infos
}
