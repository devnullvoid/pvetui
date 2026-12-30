package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func newPluginInstallCmd() *cobra.Command {
	var path, digest, requestedVersion string
	var yes bool
	cmd := &cobra.Command{
		Use:   "install ID",
		Short: "Install an external plugin from the registry or a verified local ZIP",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var manifest extensions.Manifest
			var err error
			if path == "" {
				if digest != "" {
					return fmt.Errorf("--sha256 requires --file")
				}
				manifest, err = changeRegistryPlugin(cmd, args[0], requestedVersion, yes, false)
			} else {
				if digest == "" || requestedVersion != "" {
					return fmt.Errorf("local ZIP installation requires --sha256 and does not accept --version")
				}
				manifest, err = installLocalPlugin(args[0], path, digest)
			}
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Installed %s. Enable it in plugins.enabled.\n", manifest.ID)
			return err
		},
	}
	cmd.Flags().StringVar(&path, "file", "", "Path to a single-plugin ZIP")
	cmd.Flags().StringVar(&digest, "sha256", "", "Trusted SHA-256 checksum for the ZIP")
	cmd.Flags().StringVar(&requestedVersion, "version", "", "Select a specific registry release")
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm registry installation")
	_ = cmd.MarkFlagFilename("file", "zip")
	return cmd
}

func newPluginUpdateCmd() *cobra.Command {
	var requestedVersion string
	var yes bool
	cmd := &cobra.Command{
		Use:   "update ID",
		Short: "Update an installed registry plugin",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			manifest, err := changeRegistryPlugin(cmd, args[0], requestedVersion, yes, true)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Updated %s. Restart any open TUI session to load it.\n", manifest.ID)
			return err
		},
	}
	cmd.Flags().StringVar(&requestedVersion, "version", "", "Select a specific newer registry release")
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm registry update")
	return cmd
}

func installLocalPlugin(id, path, digest string) (extensions.Manifest, error) {
	archive, err := os.Open(path) // #nosec G304 -- path is the archive explicitly supplied with --file.
	if err != nil {
		return extensions.Manifest{}, fmt.Errorf("open plugin ZIP: %w", err)
	}
	defer func() { _ = archive.Close() }()
	return extensions.InstallPackage(extensions.Directory(), id, archive, digest)
}

func newPluginRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove ID",
		Short: "Remove an external plugin and retain its data",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := extensions.RemovePackage(extensions.Directory(), args[0]); err != nil {
				return err
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Removed %s. Plugin data is preserved.\n", args[0])
			return err
		},
	}
}
