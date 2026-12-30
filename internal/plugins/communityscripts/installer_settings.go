package communityscripts

import (
	"fmt"
	"path/filepath"

	"github.com/devnullvoid/pvetui/internal/config"
)

// InstallerSettingsRequest carries installer flags and the selected profile's migration input.
type InstallerSettingsRequest struct {
	Script         Script                         `json:"script"`
	Guest          bool                           `json:"guest"`
	NonInteractive bool                           `json:"non_interactive"`
	HostDefaults   bool                           `json:"host_defaults"`
	IgnoreDefaults bool                           `json:"ignore_defaults"`
	Overrides      []string                       `json:"overrides,omitempty"`
	ConfigDir      string                         `json:"config_dir"`
	Profile        string                         `json:"profile"`
	Legacy         config.CommunityScriptDefaults `json:"legacy"`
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
	if !filepath.IsAbs(req.ConfigDir) {
		return result, fmt.Errorf("installer settings requires an absolute configuration directory")
	}
	settings, err := loadProfileDefaultsAt(req.ConfigDir, req.Profile, req.Legacy)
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
