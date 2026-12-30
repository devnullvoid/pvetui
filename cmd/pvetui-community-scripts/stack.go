package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
)

func prepareStackInstaller(req extensions.StackRequest) (extensions.StackResult, error) {
	var script communityscripts.Script
	if len(req.Prepared) == 0 {
		var err error
		script, err = communityscripts.ResolveCatalogInstall(req.Reference, false)
		if err != nil {
			return extensions.StackResult{}, err
		}
	} else if err := json.Unmarshal(req.Prepared, &script); err != nil {
		return extensions.StackResult{}, err
	}
	if script.IsDev && !strings.HasPrefix(req.Reference, "dev:") {
		return extensions.StackResult{}, fmt.Errorf("development script %q requires an explicit dev:ct/ path", req.Reference)
	}
	if (!communityscripts.IsScriptPath(req.Reference) && script.Slug != req.Reference) ||
		script.Type != "ct" || script.Privileged || script.SupportsGuestInstall() {
		return extensions.StackResult{}, fmt.Errorf("script %q is not a supported unprivileged LXC installer", req.Reference)
	}
	if len(req.Prepared) == 0 {
		data, err := json.Marshal(script)
		return extensions.StackResult{Prepared: data}, err
	}
	var env []communityscripts.EnvOverride
	for _, name := range slices.Sorted(maps.Keys(req.Overrides)) {
		env = append(env, communityscripts.EnvOverride{Name: name, Value: req.Overrides[name]})
	}
	result, err := communityscripts.QueryCatalog(communityscripts.CatalogRequest{Mode: "prepare", Plan: &communityscripts.CatalogPlan{
		User: req.SSHUser, Script: script, Env: env, Preset: communityscripts.UnattendedPreset(script, req.HostDefaults), NonInteractive: true,
	}})
	return extensions.StackResult{Command: result.RemoteCommand}, err
}
