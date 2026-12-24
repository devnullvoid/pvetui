package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/display"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/components"
	"github.com/devnullvoid/pvetui/internal/ui/plugins"
	"github.com/devnullvoid/pvetui/pkg/api"
)

// RunApp creates and starts the application using the component-based architecture.
func RunApp(ctx context.Context, client *api.Client, cfg *config.Config, configPath string, initialGroup string) error {
	app := components.NewApp(ctx, client, cfg, configPath, initialGroup)

	installed, invalid, err := extensions.Discover(extensions.Directory())
	for _, issue := range invalid {
		fmt.Printf("Plugin discovery: %q\n", issue.Error())
	}
	if err != nil {
		fmt.Printf("Plugin discovery: %q\n", err.Error())
	}
	pluginInstances, missing, metadata := plugins.WithInstalled(cfg, installed)
	catalog := make([]components.PluginInfo, len(metadata))
	for i, entry := range metadata {
		catalog[i] = components.PluginInfo{
			ID:          entry.ID,
			Name:        entry.Name,
			Description: entry.Description,
		}
	}
	app.SetPluginCatalog(catalog)

	for i, id := range missing {
		if id == "guest-insights" || id == "command-runner" {
			missing[i] = id + " (install the external package)"
		}
	}
	if len(missing) > 0 {
		fmt.Println(display.IconText("⚠️", fmt.Sprintf("Unavailable plugins: %s", strings.Join(missing, ", ")), cfg.ShowIcons))
	}

	if err := app.InitializePlugins(ctx, pluginInstances); err != nil {
		return err
	}

	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := app.ShutdownPlugins(shutdownCtx); err != nil {
			fmt.Println(display.IconText("⚠️", fmt.Sprintf("Failed to shutdown plugins: %v", err), cfg.ShowIcons))
		}
	}()

	return app.Run()
}
