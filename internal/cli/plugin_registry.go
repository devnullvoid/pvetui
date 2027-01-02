package cli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/version"
)

func loadPluginRegistry(cmd *cobra.Command, registry *extensions.RegistryClient) (extensions.RegistryIndex, error) {
	indexURL, _ := cmd.Flags().GetString("registry")
	if indexURL == "" {
		indexURL = extensions.ResolveRegistryURL(pluginRegistrationConfig(os.Args[1:]).Plugins.Registry)
	}
	if indexURL == "" {
		return extensions.RegistryIndex{}, fmt.Errorf("set --registry or PVETUI_PLUGIN_REGISTRY to an HTTPS registry index")
	}
	return registry.Load(cmd.Context(), indexURL)
}

func newPluginSearchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search [QUERY]",
		Short: "Find compatible plugins in the registry",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			registry := extensions.NewRegistryClient(nil)
			index, err := loadPluginRegistry(cmd, registry)
			if err != nil {
				return err
			}
			query := ""
			if len(args) > 0 {
				query = args[0]
			}
			host := version.GetBuildInfo()
			matches, err := index.Search(query, host.Version, host.OS+"-"+host.Arch)
			if err != nil {
				return err
			}
			if getOutputFormat(cmd) != outputTable {
				return writeJSON(cmd.OutOrStdout(), matches, "  ")
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(writer, "ID\tVERSION\tPUBLISHER\tNAME")
			for _, match := range matches {
				_, _ = fmt.Fprintf(writer, "%s\t%s\t%q\t%q\n", match.ID, match.Version, match.Publisher, match.Name)
			}
			return writer.Flush()
		},
	}
}

func changeRegistryPlugin(cmd *cobra.Command, id, requestedVersion string, yes, update bool) (extensions.Manifest, error) {
	registry := extensions.NewRegistryClient(nil)
	index, err := loadPluginRegistry(cmd, registry)
	if err != nil {
		return extensions.Manifest{}, err
	}
	host := version.GetBuildInfo()
	selected, err := index.Resolve(id, requestedVersion, host.Version, host.OS+"-"+host.Arch)
	if err != nil {
		return extensions.Manifest{}, err
	}

	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Plugin %s %s by %q\nSource %q\nPlatform %s, pvetui >= %s",
		selected.ID, selected.Version, selected.Publisher, selected.Repository, selected.Platform, selected.MinPvetui)
	if selected.Before != "" {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), " and < %s", selected.Before)
	}
	_, _ = fmt.Fprintln(cmd.ErrOrStderr())
	if !yes {
		return extensions.Manifest{}, fmt.Errorf("review the publisher and source, then pass --yes to continue")
	}
	if update {
		return registry.Update(cmd.Context(), extensions.Directory(), selected)
	}
	return registry.Install(cmd.Context(), extensions.Directory(), selected)
}
