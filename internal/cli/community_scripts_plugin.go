package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/devnullvoid/pvetui/internal/extensions"
	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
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

func communityScriptCatalogSearch(ctx context.Context, reference string, complete bool) ([]core.Script, error) {
	mode := "search"
	if complete {
		mode = "complete"
	}
	result, err := runCommunityScriptCatalog(ctx, core.CatalogRequest{Mode: mode, Reference: reference})
	return result.Scripts, err
}

func communityScriptCatalogLookup(ctx context.Context, mode, reference string, skipURLCheck bool) (core.Script, error) {
	result, err := runCommunityScriptCatalog(ctx, core.CatalogRequest{Mode: mode, Reference: reference, SkipURLCheck: skipURLCheck})
	return result.Script, err
}
