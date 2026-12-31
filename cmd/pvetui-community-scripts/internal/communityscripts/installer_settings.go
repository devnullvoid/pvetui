package communityscripts

import (
	"fmt"
)

// InstallerSettingsRequest carries installer flags and the selected profile's migration input.
type InstallerSettingsRequest struct {
	Script         Script   `json:"script"`
	Guest          bool     `json:"guest"`
	NonInteractive bool     `json:"non_interactive"`
	HostDefaults   bool     `json:"host_defaults"`
	IgnoreDefaults bool     `json:"ignore_defaults"`
	Overrides      []string `json:"overrides,omitempty"`
	DataDir        string   `json:"data_dir"`
	Profile        string   `json:"profile"`
	Legacy         string   `json:"legacy"`
}

// InstallerSettings contains the effective override values and installer preset.
type InstallerSettings struct {
	Env    []EnvOverride `json:"env,omitempty"`
	Preset string        `json:"preset"`
}

func resolveInstallerSettings(req InstallerSettingsRequest) (InstallerSettings, error) {
	var result InstallerSettings
	seen := make(map[string]bool)
	for _, raw := range req.Overrides {
		override, err := ParseEnvOverride(raw)
		if err != nil {
			return result, err
		}
		if seen[override.Name] {
			return result, fmt.Errorf("duplicate community script override %q", override.Name)
		}
		seen[override.Name] = true
		result.Env = append(result.Env, override)
	}
	if req.HostDefaults && (!req.NonInteractive || req.Guest || UnattendedPreset(req.Script, true) != "mydefaults") {
		return result, fmt.Errorf("--host-defaults requires an unattended LXC install on the node")
	}
	if req.NonInteractive {
		result.Preset = UnattendedPreset(req.Script, req.HostDefaults)
	}
	if req.IgnoreDefaults || req.HostDefaults || req.Guest || UnattendedPreset(req.Script, false) != "generated" {
		return result, nil
	}
	settings, err := LoadProfileDefaultsAt(req.DataDir, req.Profile, req.Legacy)
	if err != nil {
		return result, err
	}
	env, configured, err := ProfileInstallEnv(settings, result.Env)
	result.Env = env
	if configured && result.Preset == "" {
		result.Preset = "default"
	}
	return result, err
}
