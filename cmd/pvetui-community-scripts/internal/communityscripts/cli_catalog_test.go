package communityscripts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCatalogSeparatesPreviewFromExecution(t *testing.T) {
	script, err := ParseRepositoryScript("ct/alpine.sh")
	require.NoError(t, err)
	plan := &CatalogPlan{
		User: "root", Script: script, NonInteractive: true,
		Env: []EnvOverride{{Name: "var_pw", Value: "example-test-value"}},
	}
	preview, err := QueryCatalog(CatalogRequest{Mode: "plan", Plan: plan})
	require.NoError(t, err)
	require.Contains(t, preview.RemoteCommand, "[redacted]")
	require.NotContains(t, preview.RemoteCommand, "example-test-value")
	provision, err := QueryCatalog(CatalogRequest{Mode: "prepare", Plan: plan})
	require.NoError(t, err)
	require.Contains(t, provision.RemoteCommand, "example-test-value")
	require.NotContains(t, provision.RemoteCommand, "[redacted]")
}

func TestExplicitCommunityScriptCannotSkipVerification(t *testing.T) {
	_, err := ResolveCatalogInstall("ct/netalertx", true)
	require.ErrorContains(t, err, "require URL verification")
}

func TestCommunityScriptToOutput(t *testing.T) {
	out := DescribeScript(Script{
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
	require.Equal(t, "community-scripts/DevScripts", out.SourceRepo)
	require.Equal(t, RawGitHubDevRepo+"/ct/affine.sh", out.ScriptURL)
	require.Equal(t, []string{"productivity"}, out.Categories)
	require.True(t, out.Updateable)
}

func TestRedactCommunityScriptEnv(t *testing.T) {
	env := RedactEnvOverrides([]EnvOverride{
		{Name: "var_hostname", Value: "grafana"},
		{Name: "var_pw", Value: "secret"},
		{Name: "var_github_token", Value: "ghp_secret"},
	})

	require.Equal(t, "grafana", env[0].Value)
	require.Equal(t, "[redacted]", env[1].Value)
	require.Equal(t, "[redacted]", env[2].Value)
}
