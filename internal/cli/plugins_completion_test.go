package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestPluginRunCompletesManifestIDs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	dir := filepath.Join(extensions.Directory(), "sample-plugin")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"protocol_version":1,"id":"sample-plugin","name":"Sample","actions":[{"id":"show","label":"Show","scope":"global"},{"id":"catalog","label":"Catalog","scope":"global","structured_result":true}]}`), 0o600))

	writeCompletionExecutable(t, dir)
	values, directive := completePluginRun(nil, nil, "sam")
	require.Equal(t, []string{"sample-plugin\tSample"}, values)
	require.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
	values, _ = completePluginRun(nil, []string{"sample-plugin"}, "")
	require.Equal(t, []string{"show\tShow"}, values)
}

func TestRegisterPluginCommandsUsesManifestAndEnablement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample-plugin")
	require.NoError(t, os.Mkdir(path, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(path, "manifest.json"), []byte(`{
		"protocol_version":1,"id":"sample-plugin","name":"Sample",
		"actions":[{"id":"cli","label":"CLI","scope":"global","structured_result":true}],
		"cli":{"name":"sample","aliases":["example"],"summary":"Sample command","commands":[{"name":"show","summary":"Show sample","arguments":["name"],"action":"cli","complete":true}]}
	}`), 0o600))
	writeCompletionExecutable(t, path)
	root := &cobra.Command{Use: "pvetui"}
	cfg := config.NewConfig()
	registerPluginCommands(root, cfg, dir)
	require.Empty(t, root.Commands())
	cfg.Plugins.Enabled = []string{"sample-plugin"}
	registerPluginCommands(root, cfg, dir)
	sub, rest, err := root.Find([]string{"example", "show", "alpine"})
	require.NoError(t, err)
	require.Equal(t, []string{"alpine"}, rest)
	require.Equal(t, "show <name>", sub.Use)
	require.NotNil(t, sub.ValidArgsFunction)
	aliases, _ := completeCommandAliases(root, nil, "exa")
	require.Equal(t, []string{"example\tSample command"}, aliases)
	registerPluginCommands(root, cfg, dir)
	require.Len(t, root.Commands(), 1)
}

func TestPluginRegistrationKeepsStdoutCleanWithLegacyConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte("addr: https://pve.example\nplugins:\n  enabled: [sample-plugin]\n"), 0o600))
	var cfg *config.Config
	var stdout string
	stderr := captureStderr(t, func() {
		stdout = captureStdout(t, func() {
			cfg = pluginRegistrationConfig([]string{"--config", path})
		})
	})
	require.Equal(t, []string{"sample-plugin"}, cfg.Plugins.Enabled)
	require.Empty(t, stdout)
	require.Contains(t, stderr, "Migrated legacy configuration")
}

func writeCompletionExecutable(t *testing.T, dir string) {
	t.Helper()
	name := "plugin"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	// #nosec G306 -- Discovery checks executable permissions on this test fixture.
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0o700))
}
