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
	primary := `{"scripts":[]}`
	var calls int
	fetch := func(endpoint string, dest any) error {
		calls++
		if endpoint == GitHubAPIRepo+"/git/trees/main?recursive=1" {
			return json.Unmarshal([]byte(`{"tree":[{"type":"blob","mode":"100644","path":"ct/docker.sh"}]}`), dest)
		}
		require.Equal(t, publicIndexURL, endpoint)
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
	primary = `{"scripts":[{"name":"Docker","slug":"docker","type":"lxc","status":"disabled"}]}`
	scripts, err := fetchScripts(c, fetch)
	require.NoError(t, err)
	require.Len(t, scripts, 1)
	require.False(t, scripts[0].DiscoveryOnly)
	require.True(t, scripts[0].IsDisabled)
	require.Equal(t, 3, calls)
}

func TestPublicIndexMapping(t *testing.T) {
	scripts, err := fetchPublicIndex(func(_ string, dest any) error {
		return json.Unmarshal([]byte(`{"scripts":[
			{"name":"Dockge","slug":"dockge","type":"addon","status":"active"},
			{"name":"Old VM","slug":"old","type":"vm","status":"deleted"},
			{"name":"Unknown","slug":"unknown","type":"lxc","status":"unknown"},
			{"name":"Invalid","slug":"../invalid","type":"lxc","status":"active"}
		]}`), dest)
	})
	require.NoError(t, err)
	require.Len(t, scripts, 3)
	require.Equal(t, "tools/addon/dockge.sh", scripts[0].ScriptPath)
	require.True(t, scripts[0].SupportsGuestInstall())
	require.False(t, scripts[0].IsDisabled)
	require.True(t, scripts[1].IsDeleted)
	require.True(t, scripts[2].IsDisabled)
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
	_, err = BuildRemoteInstallCommandWithMode("root", script, nil, "", false)
	require.ErrorContains(t, err, "discovery-only")
	_, err = BuildRemoteInstallInLXCCommandWithEnv("root", 100, script, nil, "", true)
	require.ErrorContains(t, err, "discovery-only")
}

func TestRepositoryCatalogRejectsTruncation(t *testing.T) {
	scripts, err := fetchRepositoryCatalog(func(_ string, dest any) error {
		return json.Unmarshal([]byte(`{"truncated":true}`), dest)
	})
	require.ErrorContains(t, err, "truncated")
	require.Nil(t, scripts)
}

func TestParseRepositoryScript(t *testing.T) {
	for _, tc := range []struct{ ref, url, kind string }{
		{"ct/netalertx", RawGitHubRepo + "/ct/netalertx.sh", "ct"},
		{"dev:tools/addon/example.sh", RawGitHubDevRepo + "/tools/addon/example.sh", "tools"},
	} {
		script, err := ParseRepositoryScript(tc.ref)
		require.NoError(t, err)
		require.Equal(t, tc.url, RawScriptURL(script))
		require.Equal(t, tc.kind, script.Type)
		command, err := BuildRemoteInstallCommandWithMode("root", script, nil, "", true)
		require.NoError(t, err)
		require.Contains(t, command, tc.url)
	}
	for _, ref := range []string{"", "netalertx", "../ct/netalertx.sh", "ct/../foo", "https://example.test/ct/foo.sh", "ct/foo?x=1", "install/foo.sh"} {
		_, err := ParseRepositoryScript(ref)
		require.Error(t, err, ref)
	}
}

func TestFindScriptWithOptionalExtension(t *testing.T) {
	script, err := ParseRepositoryScript("ct/alpine")
	require.NoError(t, err)
	for _, ref := range []string{"ct/alpine.sh", "ct/alpine", "alpine"} {
		got, err := FindScript([]Script{script}, ref)
		require.NoError(t, err)
		require.Equal(t, script, got)
	}
}
