package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func newPluginInstallCmd() *cobra.Command {
	var path, digest string
	cmd := &cobra.Command{
		Use:   "install ID",
		Short: "Install an external plugin from a verified local ZIP",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if path == "" || digest == "" {
				return fmt.Errorf("install requires --file and --sha256")
			}
			archive, err := os.Open(path) // #nosec G304 -- path is the archive explicitly supplied with --file.
			if err != nil {
				return fmt.Errorf("open plugin ZIP: %w", err)
			}
			defer func() { _ = archive.Close() }()
			manifest, err := extensions.InstallPackage(extensions.Directory(), args[0], archive, digest)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Installed %s. Enable it in plugins.enabled.\n", manifest.ID)
			return err
		},
	}
	cmd.Flags().StringVar(&path, "file", "", "Path to a single-plugin ZIP")
	cmd.Flags().StringVar(&digest, "sha256", "", "Trusted SHA-256 checksum for the ZIP")
	_ = cmd.MarkFlagFilename("file", "zip")
	return cmd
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
