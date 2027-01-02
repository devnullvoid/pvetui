package extensions

import (
	"fmt"

	"github.com/devnullvoid/pvetui/internal/config"
	"gopkg.in/yaml.v3"
)

// LegacyProfile projects one declared legacy mapping from a selected profile.
func (action Action) LegacyProfile(cfg *config.Config, profile string) (string, error) {
	if action.LegacyProfileKey == "" {
		return "", nil
	}
	settings, ok := cfg.Profiles[profile].Extra[action.LegacyProfileKey].(map[string]any)
	if !ok {
		return "", nil
	}
	data, err := yaml.Marshal(settings)
	if err != nil {
		return "", fmt.Errorf("encode legacy plugin profile settings: %w", err)
	}
	return string(data), nil
}

// ReadLegacyProfiles adds the requested mapping for the target and any listed profiles.
func (input *Input) ReadLegacyProfiles(cfg *config.Config, action Action) error {
	if action.LegacyProfileKey == "" {
		return nil
	}
	input.LegacyProfiles = make(map[string]string)
	for _, profile := range append([]string{input.SourceProfile}, input.Profiles...) {
		settings, err := action.LegacyProfile(cfg, profile)
		if err != nil {
			return err
		}
		if settings != "" {
			input.LegacyProfiles[profile] = settings
		}
	}
	return nil
}
