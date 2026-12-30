package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	cs "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
)

func planInstaller(req extensions.CLIRequest) (extensions.CLIResult, error) {
	var result extensions.CLIResult
	target := req.Target
	if target == nil || target.SSHUser == "" {
		return result, fmt.Errorf("SSH user not configured; set ssh_user in config or use --ssh-user")
	}
	ref := req.Args[0]
	script, err := cs.ResolveCatalogInstall(ref, !cs.IsScriptPath(ref))
	if err != nil {
		return result, err
	}
	var legacy config.CommunityScriptDefaults
	if len(target.LegacyDefaults) != 0 {
		if err := json.Unmarshal(target.LegacyDefaults, &legacy); err != nil {
			return result, err
		}
	}
	flag := func(name string) bool {
		values := req.Flags[name]
		return len(values) == 1 && values[0] == "true"
	}
	unattended := flag("yes") || flag("non-interactive")
	resolved, err := cs.QueryCatalog(cs.CatalogRequest{Mode: "settings", Settings: &cs.InstallerSettingsRequest{
		Script: script, Guest: target.GuestID != 0, NonInteractive: unattended, HostDefaults: flag("host-defaults"),
		IgnoreDefaults: flag("ignore-profile-defaults"), Overrides: req.Flags["set"], Profile: target.Profile,
		ConfigDir: target.ConfigDir, Legacy: legacy,
	}})
	if err != nil {
		return result, err
	}
	env := cs.RedactEnvOverrides(resolved.Settings.Env)
	plan, err := cs.QueryCatalog(cs.CatalogRequest{Mode: "plan", Plan: &cs.CatalogPlan{
		User: target.SSHUser, GuestID: target.GuestID, Script: script, Env: env,
		Preset: resolved.Settings.Preset, NonInteractive: unattended,
	}})
	if err != nil {
		return result, err
	}
	info := cs.DescribeScript(script)
	result.JSON, err = json.Marshal(struct {
		Node           string           `json:"node"`
		Host           string           `json:"host"`
		SSHUser        string           `json:"ssh_user"`
		NonInteractive bool             `json:"non_interactive"`
		Env            []cs.EnvOverride `json:"env,omitempty"`
		RemoteCommand  string           `json:"remote_command"`
		Script         cs.ScriptOutput  `json:"script"`
		Guest          json.RawMessage  `json:"guest,omitempty"`
	}{target.Node, target.Host, target.SSHUser, unattended, env, plan.RemoteCommand, info, target.Guest})
	var guest string
	if target.GuestID != 0 {
		guest = fmt.Sprintf("%d/%s/%s", target.GuestID, target.GuestName, target.GuestType)
	}
	overrides := make([]string, 0, len(env))
	for _, item := range env {
		overrides = append(overrides, item.Name+"="+item.Value)
	}
	result.Columns = []string{"FIELD", "VALUE"}
	result.Rows = [][]string{
		{"Node", target.Node}, {"Host", target.Host}, {"SSH User", target.SSHUser},
		{"Script", info.Slug}, {"Script URL", info.ScriptURL}, {"Guest", guest},
		{"Non-interactive", fmt.Sprintf("%t", unattended)}, {"Overrides", strings.Join(overrides, ", ")},
		{"Remote Command", plan.RemoteCommand},
	}
	return result, err
}
