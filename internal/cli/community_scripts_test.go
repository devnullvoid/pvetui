package cli

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/internal/config"
	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestPrepareFallbackCommunityScriptInstall(t *testing.T) {
	const ref = "ct/netalertx.sh"
	script := core.Script{Slug: "netalertx", ScriptPath: ref, DiscoveryOnly: true}
	for _, tc := range []struct {
		name, arg, wantErr                  string
		unattended, skipCheck, found, check bool
	}{
		{name: "explicit path", arg: ref, found: true, check: true},
		{name: "slug", arg: "netalertx", wantErr: "exact path"},
		{name: "case mismatch", arg: "CT/netalertx.sh", wantErr: "exact path"},
		{name: "unattended", arg: ref, unattended: true, wantErr: "interactive install"},
		{name: "skip verification", arg: ref, skipCheck: true, wantErr: "URL verification"},
		{name: "missing file", arg: ref, check: true, wantErr: "script URL not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked := false
			installer, err := prepareCommunityScriptInstall(script, tc.arg, tc.unattended, tc.skipCheck, func(candidate core.Script) (bool, error) {
				checked = true
				require.Equal(t, core.RawGitHubRepo+"/"+ref, core.RawScriptURL(candidate))
				return tc.found, nil
			})
			require.Equal(t, tc.check, checked)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.False(t, installer.DiscoveryOnly)
			require.ErrorContains(t, validateCommunityScriptInstall(script), "discovery-only")
			command, err := core.BuildRemoteInstallCommand("root", installer, nil, "")
			require.NoError(t, err)
			require.Contains(t, command, core.RawGitHubRepo+"/"+ref)
		})
	}
}

func TestCommunityScriptProfileSettings(t *testing.T) {
	cfg := &config.Config{ActiveProfile: "active", Profiles: map[string]config.ProfileConfig{
		"active": {CommunityScriptDefaults: config.CommunityScriptDefaults{VLAN: 10}},
		"source": {CommunityScriptDefaults: config.CommunityScriptDefaults{VLAN: 20, TemplateStorage: "local"}},
	}}
	for _, tc := range []struct {
		name, source, scriptType, flag, preset string
		want                                   []core.EnvOverride
	}{
		{name: "interactive defaults", scriptType: "ct", preset: "default", want: []core.EnvOverride{{Name: "var_vlan", Value: "10"}}},
		{name: "explicit overrides source profile", source: "source", scriptType: "ct", flag: "yes", preset: "generated", want: []core.EnvOverride{{Name: "var_template_storage", Value: "local"}}},
		{name: "manual install", scriptType: "ct", flag: "ignore-profile-defaults"},
		{name: "node defaults only", scriptType: "ct", flag: "host-defaults", preset: "mydefaults"},
		{name: "VM unchanged", scriptType: "vm"},
		{name: "tool unchanged", scriptType: "addon"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			addCommunityScriptDeployFlags(cmd)
			var explicit []core.EnvOverride
			if tc.flag != "" {
				require.NoError(t, cmd.Flags().Set(tc.flag, "true"))
			}
			if tc.flag == "host-defaults" {
				require.NoError(t, cmd.Flags().Set("yes", "true"))
			}
			if tc.source != "" {
				explicit = []core.EnvOverride{{Name: "var_vlan", Value: "30"}}
			}
			env, preset, err := communityScriptInstallSettings(cmd, cfg, tc.source, core.Script{Type: tc.scriptType}, "", explicit)
			require.NoError(t, err)
			require.Equal(t, tc.preset, preset)
			require.Equal(t, append(tc.want, explicit...), env)
		})
	}
}

func TestEnsureCommunityScriptsEnabled(t *testing.T) {
	session := &cliSession{cfg: &config.Config{}}
	require.ErrorContains(t, ensureCommunityScriptsEnabled(session), "not enabled")

	session.cfg.Plugins.Enabled = []string{"ansible", communityScriptsPluginID}
	require.NoError(t, ensureCommunityScriptsEnabled(session))
}

func TestCommunityScriptToOutput(t *testing.T) {
	out := communityScriptToOutput(core.Script{
		Name:          "AFFiNE",
		Slug:          "affine",
		Description:   "Docs",
		Categories:    []string{"productivity"},
		Type:          "ct",
		ScriptPath:    "ct/affine.sh",
		Website:       "https://affine.pro",
		Documentation: "https://docs.affine.pro",
		ConfigPath:    "/opt/affine/.env",
		InterfacePort: 3010,
		Updateable:    true,
		IsDev:         true,
	})

	require.Equal(t, "AFFiNE", out.Name)
	require.Equal(t, "affine", out.Slug)
	require.Equal(t, "community-scripts/ProxmoxVED", out.SourceRepo)
	require.Equal(t, core.RawGitHubDevRepo+"/ct/affine.sh", out.ScriptURL)
	require.Equal(t, []string{"productivity"}, out.Categories)
	require.True(t, out.Updateable)
}

func TestRedactCommunityScriptEnv(t *testing.T) {
	env := redactCommunityScriptEnv([]core.EnvOverride{
		{Name: "var_hostname", Value: "grafana"},
		{Name: "var_pw", Value: "secret"},
		{Name: "var_github_token", Value: "ghp_secret"},
	})

	require.Equal(t, "grafana", env[0].Value)
	require.Equal(t, "[redacted]", env[1].Value)
	require.Equal(t, "[redacted]", env[2].Value)
}

func TestDetectCreatedGuests(t *testing.T) {
	before := []*api.VM{
		{ID: 100, Name: "old", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
		{ID: 102, Name: "existing-duplicate-id", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
	}
	after := []*api.VM{
		{ID: 100, Name: "old", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
		{ID: 102, Name: "existing-duplicate-id", Node: "pve01", Type: api.VMTypeLXC, SourceProfile: "pve01"},
		{ID: 102, Name: "prometheus", Node: "pve02", Type: api.VMTypeLXC, Status: api.VMStatusRunning, SourceProfile: "pve02"},
		{ID: 103, Name: "other-node", Node: "pve03", Type: api.VMTypeLXC, SourceProfile: "pve03"},
	}

	created := detectCreatedGuests(before, after, "pve02")
	require.Len(t, created, 1)
	require.Equal(t, 102, created[0].ID)
	require.Equal(t, "prometheus", created[0].Name)
}
