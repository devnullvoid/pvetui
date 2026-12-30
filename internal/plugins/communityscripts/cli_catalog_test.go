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
