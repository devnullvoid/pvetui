package cli

import (
	"os"
	"path/filepath"
	"testing"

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

	values, directive := completePluginRun(nil, nil, "sam")
	require.Equal(t, []string{"sample-plugin\tSample"}, values)
	require.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
	values, _ = completePluginRun(nil, []string{"sample-plugin"}, "")
	require.Equal(t, []string{"show\tShow"}, values)
}
