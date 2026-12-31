package communityscripts

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/devnullvoid/pvetui/internal/cache"
	"github.com/stretchr/testify/require"
)

func TestEnrichScriptDetails(t *testing.T) {
	c := cache.NewMemoryCache()
	t.Cleanup(func() { require.NoError(t, c.Close()) })
	script, err := ParseRepositoryScript("ct/example")
	require.NoError(t, err)
	script.DiscoveryOnly = true
	fetch := func(endpoint string, dest any) error {
		require.Equal(t, publicDetailURL+"?slug=example", endpoint)
		return json.Unmarshal([]byte(`{"script":{"slug":"example","name":"Example","description":"<p>Example app</p>","port":8080,
			"expand":{"type":{"type":"lxc"},"categories":[{"name":"Networking"}]},
			"install_methods":[{"script":"ct/example.sh","config_path":"/etc/example.conf"}]}}`), dest)
	}
	got := enrichScriptDetails(script, c, fetch)
	require.Equal(t, "Example app", got.Description)
	require.Equal(t, 8080, got.InterfacePort)
	require.Equal(t, []string{"Networking"}, got.Categories)
	require.Equal(t, "/etc/example.conf", got.ConfigPath)
	require.Equal(t, script.ScriptPath, got.ScriptPath)
	require.True(t, got.DiscoveryOnly)

	addon, err := ParseRepositoryScript("tools/addon/example")
	require.NoError(t, err)
	noFetch := func(string, any) error {
		t.Fatal("details should be cached")
		return nil
	}
	require.Equal(t, addon, enrichScriptDetails(addon, c, noFetch))
	script.IsDisabled = true
	require.True(t, enrichScriptDetails(script, c, noFetch).IsDisabled)
	require.NoError(t, c.Delete("public_script_detail_v1:example"))
	require.Equal(t, script, enrichScriptDetails(script, c, func(string, any) error {
		return errors.New("details unavailable")
	}))
	require.Equal(t, "Example app", enrichScriptDetails(script, c, fetch).Description)
}

func TestLookupUnlistedDevelopmentScript(t *testing.T) {
	c := cache.NewMemoryCache()
	t.Cleanup(func() { require.NoError(t, c.Close()) })
	var calls int
	fetch := func(endpoint string, dest any) error {
		calls++
		require.Equal(t, publicDetailURL+"?slug=opentelemetry-collector", endpoint)
		return json.Unmarshal([]byte(`{"script":{"slug":"opentelemetry-collector","name":"OpenTelemetry Collector","is_dev":true,
			"expand":{"type":{"type":"addon"}}}}`), dest)
	}
	for _, ref := range []string{"opentelemetry-collector", "dev:opentelemetry-collector"} {
		script, err := lookupScriptDetails(ref, c, fetch)
		require.NoError(t, err)
		require.True(t, script.IsDev)
		require.Equal(t, RawGitHubDevRepo+"/tools/addon/opentelemetry-collector.sh", RawScriptURL(script))
	}
	require.Equal(t, 1, calls)
}
