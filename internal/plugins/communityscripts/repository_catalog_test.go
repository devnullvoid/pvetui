package communityscripts

import (
	"encoding/json"
	"testing"

	"github.com/devnullvoid/pvetui/internal/cache"
	"github.com/stretchr/testify/require"
)

func TestFetchScriptsFallbackAndRecovery(t *testing.T) {
	c := cache.NewMemoryCache()
	t.Cleanup(func() { require.NoError(t, c.Close()) })
	primary := `{"items":[]}`
	var calls int
	fetch := func(endpoint string, dest any) error {
		calls++
		if endpoint == GitHubAPIRepo+"/git/trees/main?recursive=1" {
			return json.Unmarshal([]byte(`{"tree":[{"type":"blob","mode":"100644","path":"ct/docker.sh"}]}`), dest)
		}
		return json.Unmarshal([]byte(primary), dest)
	}

	for range 2 {
		scripts, err := fetchScripts(c, fetch)
		require.NoError(t, err)
		require.Len(t, scripts, 1)
		require.True(t, scripts[0].DiscoveryOnly)
	}
	require.Equal(t, 2, calls)

	// Simulate fallback expiry; the primary catalog should become authoritative again.
	require.NoError(t, c.Delete(repositoryCatalogCacheKey))
	primary = `{"items":[{"name":"Docker","slug":"docker","type":"lxc","is_disabled":true}]}`
	scripts, err := fetchScripts(c, fetch)
	require.NoError(t, err)
	require.Len(t, scripts, 1)
	require.False(t, scripts[0].DiscoveryOnly)
	require.True(t, scripts[0].IsDisabled)
	require.Equal(t, 3, calls)
}

func TestRepositoryCatalog(t *testing.T) {
	scripts, err := fetchRepositoryCatalog(func(endpoint string, dest any) error {
		require.Equal(t, GitHubAPIRepo+"/git/trees/main?recursive=1", endpoint)
		return json.Unmarshal([]byte(`{"tree":[
			{"type":"blob","mode":"100644","path":"tools/addon/dockge.sh"},
			{"type":"blob","mode":"100755","path":"ct/dockge.sh"},
			{"type":"blob","mode":"100644","path":"vm/example.sh"},
			{"type":"blob","mode":"100644","path":"tools/pve/example.sh"},
			{"type":"blob","mode":"100644","path":"install/dockge-install.sh"},
			{"type":"blob","mode":"120000","path":"ct/symlink.sh"},
			{"type":"blob","mode":"100644","path":"ct/sub/nested.sh"}
		]}`), dest)
	})
	require.NoError(t, err)
	require.Len(t, scripts, 4)
	for _, script := range scripts {
		require.True(t, script.DiscoveryOnly)
	}

	_, err = FindScript(scripts, "dockge")
	require.ErrorContains(t, err, "ct/dockge.sh, tools/addon/dockge.sh")
	script, err := FindScript(scripts, "tools/addon/dockge.sh")
	require.NoError(t, err)
	require.Equal(t, "tools", script.Type)
	require.True(t, script.SupportsGuestInstall())
	_, err = BuildRemoteInstallCommand("root", script, nil, "")
	require.ErrorContains(t, err, "discovery-only")
	_, err = BuildRemoteInstallInLXCCommand("root", 100, script, true)
	require.ErrorContains(t, err, "discovery-only")
}

func TestRepositoryCatalogRejectsTruncation(t *testing.T) {
	scripts, err := fetchRepositoryCatalog(func(_ string, dest any) error {
		return json.Unmarshal([]byte(`{"truncated":true}`), dest)
	})
	require.ErrorContains(t, err, "truncated")
	require.Nil(t, scripts)
}
