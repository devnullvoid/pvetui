package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/version"
)

func shouldSkipAutoInstall(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--":
			return false
		case "--version", "-v", "--help", "-h", "help", "completion", "__complete", "__completeNoDesc":
			return true
		}
		if arg == "plugin" && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			switch args[i+1] {
			case "install", "install-bundle", "update", "remove", "search", "list":
				return true
			}
		}
	}
	return false
}

func autoInstallEnabledPlugins(cfg *config.Config, args []string) {
	if cfg == nil || shouldSkipAutoInstall(args) || !cfg.Plugins.AutoInstallEnabled() || len(cfg.Plugins.Enabled) == 0 {
		return
	}
	info := version.GetBuildInfo()
	_, warnings := extensions.EnsureEnabled(context.Background(), extensions.Directory(), extensions.AutoInstallOptions{
		Enabled: cfg.Plugins.Enabled, RegistryURL: cfg.Plugins.Registry,
		HostVersion: info.Version, Platform: info.OS + "-" + info.Arch,
	})
	for _, warning := range warnings {
		fmt.Fprintln(os.Stderr, "Plugin auto-install:", warning)
	}
}
