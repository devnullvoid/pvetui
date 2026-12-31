package communityscripts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCommunityScriptProfileSettings(t *testing.T) {
	settingsHome := t.TempDir()
	legacy := map[string]string{"active": "vlan: 10", "source": "vlan: 20\ntemplate_storage: local"}
	for _, tc := range []struct {
		name, source, scriptType, flag, preset string
		want                                   []EnvOverride
	}{
		{name: "interactive defaults", scriptType: "ct", preset: "default", want: []EnvOverride{{Name: "var_vlan", Value: "10"}}},
		{name: "explicit overrides source profile", source: "source", scriptType: "ct", flag: "yes", preset: "generated", want: []EnvOverride{{Name: "var_template_storage", Value: "local"}}},
		{name: "manual install", scriptType: "ct", flag: "ignore-profile-defaults"},
		{name: "node defaults only", scriptType: "ct", flag: "host-defaults", preset: "mydefaults"},
		{name: "VM unchanged", scriptType: "vm"},
		{name: "tool unchanged", scriptType: "addon"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := InstallerSettingsRequest{DataDir: settingsHome, Script: Script{Type: tc.scriptType},
				Profile: tc.source, HostDefaults: tc.flag == "host-defaults", IgnoreDefaults: tc.flag == "ignore-profile-defaults",
				NonInteractive: tc.flag == "yes" || tc.flag == "host-defaults"}
			if req.Profile == "" {
				req.Profile = "active"
			}
			req.Legacy = legacy[req.Profile]
			var explicit []EnvOverride
			if tc.source != "" {
				req.Overrides = []string{"var_vlan=30"}
				explicit = []EnvOverride{{Name: "var_vlan", Value: "30"}}
			}
			got, err := resolveInstallerSettings(req)
			require.NoError(t, err)
			require.Equal(t, tc.preset, got.Preset)
			require.Equal(t, append(tc.want, explicit...), got.Env)
		})
	}
}
