package extensions

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/config"
)

// AutoInstallOptions configures automatic installation of missing enabled plugins.
type AutoInstallOptions struct {
	Enabled     []string
	RegistryURL string
	HostVersion string
	Platform    string
	Client      *RegistryClient
	Timeout     time.Duration
}

// ResolveRegistryURL applies registry URL precedence: environment, configured value, official default.
func ResolveRegistryURL(configured string) string {
	if value := strings.TrimSpace(os.Getenv("PVETUI_PLUGIN_REGISTRY")); value != "" {
		return value
	}
	if value := strings.TrimSpace(configured); value != "" {
		return value
	}
	return config.DefaultPluginRegistryURL
}

// EnsureEnabled installs missing enabled plugin packages from the configured registry.
// Failures are reported as warnings and never block startup or overwrite existing packages.
func EnsureEnabled(ctx context.Context, root string, opts AutoInstallOptions) ([]Manifest, []string) {
	manifests, _, err := Discover(root)
	if err != nil {
		return nil, []string{fmt.Sprintf("inspect installed plugins: %v", err)}
	}
	installed := make(map[string]bool, len(manifests))
	for _, manifest := range manifests {
		installed[manifest.ID] = true
	}
	seen := make(map[string]bool)
	var missing []string
	for _, id := range opts.Enabled {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || installed[id] {
			continue
		}
		seen[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return nil, nil
	}

	indexURL := ResolveRegistryURL(opts.RegistryURL)
	client := opts.Client
	if client == nil {
		client = NewRegistryClient(nil)
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	loadCtx, cancel := context.WithTimeout(ctx, timeout)
	index, err := client.Load(loadCtx, indexURL)
	cancel()
	if err != nil {
		return nil, []string{fmt.Sprintf("load plugin registry %s: %v", indexURL, err)}
	}

	var installedManifests []Manifest
	var warnings []string
	for _, id := range missing {
		if !identifier.MatchString(id) || !filepath.IsLocal(id) {
			warnings = append(warnings, fmt.Sprintf("invalid plugin ID %q", id))
			continue
		}
		selected, err := index.resolveAuto(id, opts.HostVersion, opts.Platform)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		manifest, err := client.Install(ctx, root, selected)
		if err != nil {
			if _, readErr := ReadManifest(filepath.Join(root, id)); readErr == nil {
				continue
			}
			warnings = append(warnings, fmt.Sprintf("install plugin %s: %v", id, err))
			continue
		}
		installedManifests = append(installedManifests, manifest)
	}
	return installedManifests, warnings
}
