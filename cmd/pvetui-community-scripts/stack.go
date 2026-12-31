package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func prepareStackInstaller(req extensions.StackRequest) (extensions.StackResult, error) {
	if err := validateStackScriptVars(req.Overrides); err != nil {
		return extensions.StackResult{}, err
	}
	if req.ValidateOnly {
		return extensions.StackResult{}, nil
	}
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
	if req.Guest == nil || req.Guest.VMID <= 0 || req.Guest.Hostname == "" || req.Guest.PendingTag == "" ||
		req.Guest.RootStorage == "" || req.Guest.ImageStorage == "" {
		return extensions.StackResult{}, fmt.Errorf("stack installer requires a guest identity and storage")
	}
	env := stackScriptEnv(*req.Guest, req.Overrides)
	result, err := communityscripts.QueryCatalog(communityscripts.CatalogRequest{Mode: "prepare", Plan: &communityscripts.CatalogPlan{
		User: req.SSHUser, Script: script, Env: env, Preset: communityscripts.UnattendedPreset(script, req.HostDefaults), NonInteractive: true,
	}})
	return extensions.StackResult{Command: result.RemoteCommand}, err
}

func validateStackScriptVars(vars map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		switch name {
		case "var_ctid", "var_hostname", "var_tags", "var_unprivileged", "var_protection",
			"var_container_storage", "var_template_storage", "var_storage",
			"var_brg", "var_bridge", "var_sdn_vnet", "var_net", "var_gateway", "var_vlan",
			"var_cpu", "var_ram", "var_disk", "var_unattended", "var_external_installer", "var_post_install":
			return fmt.Errorf("installer variable %q is reserved by stacks", name)
		}
		if err := communityscripts.ValidateEnvOverride(communityscripts.EnvOverride{Name: name, Value: vars[name]}); err != nil {
			return err
		}
	}
	return nil
}

func stackScriptEnv(guest extensions.StackGuest, vars map[string]string) []communityscripts.EnvOverride {
	bridge, ip := guest.Bridge, guest.IPv4
	if bridge == "" {
		bridge = "vmbr0"
	}
	if ip == "" {
		ip = "dhcp"
	}
	env := []communityscripts.EnvOverride{
		{Name: "var_ctid", Value: strconv.Itoa(guest.VMID)},
		{Name: "var_hostname", Value: guest.Hostname},
		{Name: "var_tags", Value: guest.PendingTag},
		{Name: "var_unprivileged", Value: "1"},
		{Name: "var_container_storage", Value: guest.RootStorage},
		{Name: "var_template_storage", Value: guest.ImageStorage},
		{Name: "var_brg", Value: bridge},
		{Name: "var_net", Value: ip},
	}
	for _, option := range []struct {
		name  string
		value int
	}{{"var_cpu", guest.Cores}, {"var_ram", guest.MemoryMB}, {"var_disk", guest.RootSizeGB}, {"var_vlan", guest.VLAN}} {
		if option.value != 0 {
			env = append(env, communityscripts.EnvOverride{Name: option.name, Value: strconv.Itoa(option.value)})
		}
	}
	if guest.Gateway != "" {
		env = append(env, communityscripts.EnvOverride{Name: "var_gateway", Value: guest.Gateway})
	}
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		env = append(env, communityscripts.EnvOverride{Name: name, Value: vars[name]})
	}
	return env
}
