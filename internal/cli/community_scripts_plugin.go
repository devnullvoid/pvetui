package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/internal/ssh"
)

func runCommunityScriptCatalog(ctx context.Context, request core.CatalogRequest) (core.CatalogResult, error) {
	dir := filepath.Join(extensions.Directory(), communityScriptsPluginID)
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return core.CatalogResult{}, fmt.Errorf("community-scripts plugin is not installed; install the external package in %s", dir)
	} else if err != nil {
		return core.CatalogResult{}, err
	}
	manifest, err := extensions.ReadManifest(dir)
	if err != nil {
		return core.CatalogResult{}, err
	}
	action, err := manifest.FindAction("catalog")
	if err != nil || !action.StructuredResult || action.Scope != "global" {
		return core.CatalogResult{}, fmt.Errorf("installed Community Scripts plugin must be upgraded for CLI catalog operations")
	}
	var result core.CatalogResult
	err = extensions.Run(ctx, dir, action, request, &result)
	return result, err
}

func communityScriptCatalogLookup(ctx context.Context, mode, reference string, skipURLCheck bool) (core.Script, error) {
	result, err := runCommunityScriptCatalog(ctx, core.CatalogRequest{Mode: mode, Reference: reference, SkipURLCheck: skipURLCheck})
	return result.Script, err
}

func executePluginInstaller(ctx context.Context, opts core.InstallOptions, guestID int) (int, error) {
	plan := core.CatalogPlan{User: opts.User, GuestID: guestID, Script: opts.Script, Env: opts.Env, Preset: opts.Preset, NonInteractive: opts.NonInteractive}
	result, err := runCommunityScriptCatalog(ctx, core.CatalogRequest{Mode: "prepare", Plan: &plan})
	if err != nil {
		return -1, err
	}
	return ssh.RunNodeCommand(ctx, ssh.NewDefaultExecutor(), opts.User, opts.Host, opts.JumpHost, opts.Keyfile,
		result.RemoteCommand, opts.NonInteractive, os.Stderr, os.Stderr)
}

func pluginInstallSettings(ctx context.Context, request core.InstallerSettingsRequest) ([]core.EnvOverride, string, error) {
	var err error
	request.ConfigDir, err = filepath.Abs(filepath.Dir(config.GetDefaultConfigPath()))
	if err != nil {
		return nil, "", err
	}
	result, err := runCommunityScriptCatalog(ctx, core.CatalogRequest{Mode: "settings", Settings: &request})
	if err != nil {
		return nil, "", err
	}
	if result.Settings == nil {
		return nil, "", fmt.Errorf("plugin returned no installer settings")
	}
	return result.Settings.Env, result.Settings.Preset, nil
}
