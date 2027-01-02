package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/devnullvoid/pvetui/internal/bootstrap"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/version"
)

// RootCmd represents the base command when called without any subcommands
var RootCmd = &cobra.Command{
	Use:   "pvetui",
	Short: "A terminal user interface for Proxmox VE",
	Long: `pvetui is a terminal user interface for managing Proxmox VE clusters.

It provides an interactive interface for managing virtual machines, containers,
nodes, and other Proxmox resources directly from the terminal.`,
	Version:       version.GetVersionString(),
	RunE:          runMainApplication,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	cfg := pluginRegistrationConfig(os.Args[1:])
	autoInstallEnabledPlugins(cfg, os.Args[1:])
	registerPluginCommands(RootCmd, cfg, extensions.Directory())
	if cmd, err := RootCmd.ExecuteC(); err != nil {
		if cmd == nil {
			cmd = RootCmd
		}
		writeCommandError(os.Stderr, getOutputFormat(cmd), err)
		os.Exit(1)
	}
}

func writeCommandError(w io.Writer, format string, err error) {
	var outputErr cliOutputError
	if format == outputJSON && errors.As(err, &outputErr) {
		_ = writeJSON(w, map[string]string{"error": err.Error()}, "")
		return
	}
	_, _ = fmt.Fprintf(w, "Error: %v\n", err)
}

// init initializes the root command and sets up flags
func init() {
	// Add persistent flags
	addPersistentFlags(RootCmd)

	// Add commands
	RootCmd.AddCommand(newConfigWizardCmd())
	RootCmd.AddCommand(newNodesCmd())
	RootCmd.AddCommand(newGuestsCmd())
	RootCmd.AddCommand(newTasksCmd())
	RootCmd.AddCommand(newStorageCmd())
	RootCmd.ValidArgsFunction = completeCommandAliases
	RootCmd.AddCommand(newStacksCmd())
	RootCmd.AddCommand(newPluginCmd())

	// Output format flag (inherited by all subcommands)
	RootCmd.PersistentFlags().StringP("output", "o", outputJSON, "Output format: json, table")
}

// runMainApplication runs the main application
func runMainApplication(cmd *cobra.Command, args []string) error {
	opts := getBootstrapOptions(cmd)

	// Bootstrap the application
	result, err := bootstrap.Bootstrap(opts)
	if err != nil {
		return fmt.Errorf("bootstrap failed: %w", err)
	}

	// If result is nil, the application should exit (e.g., version flag)
	if result == nil {
		return nil
	}

	// Start the main application
	// Handle application runtime errors differently from CLI usage errors
	if err := bootstrap.StartApplication(result); err != nil {
		// Application runtime error - exit directly without showing usage
		os.Exit(1)
	}

	return nil
}

// getBootstrapOptions converts cobra flags to BootstrapOptions
func getBootstrapOptions(cmd *cobra.Command) bootstrap.BootstrapOptions {
	configPath, _ := cmd.Flags().GetString("config")
	profile, _ := cmd.Flags().GetString("profile")
	noCache, _ := cmd.Flags().GetBool("no-cache")
	version, _ := cmd.Flags().GetBool("version")
	configWizard, _ := cmd.Flags().GetBool("config-wizard")
	listProfiles, _ := cmd.Flags().GetBool("list-profiles")

	// Get config values from viper (which handles env vars)
	addr := viper.GetString("addr")
	user := viper.GetString("user")
	password := viper.GetString("password")
	tokenID := viper.GetString("token_id")
	tokenSecret := viper.GetString("token_secret")
	realm := viper.GetString("realm")
	insecure := viper.GetBool("insecure")
	apiPath := viper.GetString("api_path")
	sshUser := viper.GetString("ssh_user")
	vmSSHUser := viper.GetString("vm_ssh_user")
	sshKeyfile := viper.GetString("ssh_keyfile")
	vmSSHKeyfile := viper.GetString("vm_ssh_keyfile")
	sshJumpHostAddr := viper.GetString("ssh_jumphost_addr")
	sshJumpHostUser := viper.GetString("ssh_jumphost_user")
	sshJumpHostKeyfile := viper.GetString("ssh_jumphost_keyfile")
	sshJumpHostPort := viper.GetInt("ssh_jumphost_port")
	debug := viper.GetBool("debug")
	cacheDir := viper.GetString("cache_dir")
	ageDir := viper.GetString("age_dir")

	// Handle show-icons flag - only override if explicitly set
	var showIconsPtr *bool
	if cmd.Flags().Changed("show-icons") {
		showIcons, _ := cmd.Flags().GetBool("show-icons")
		showIconsPtr = &showIcons
	}

	startupPage, _ := cmd.Flags().GetString("startup-page")
	return bootstrap.BootstrapOptions{
		StartupPage:            startupPage,
		ConfigPath:             configPath,
		Profile:                profile,
		NoCache:                noCache,
		Version:                version,
		ConfigWizard:           configWizard,
		ListProfiles:           listProfiles,
		FlagAddr:               addr,
		FlagUser:               user,
		FlagPassword:           password,
		FlagTokenID:            tokenID,
		FlagTokenSecret:        tokenSecret,
		FlagRealm:              realm,
		FlagInsecure:           insecure,
		FlagApiPath:            apiPath,
		FlagSSHUser:            sshUser,
		FlagVMSSHUser:          vmSSHUser,
		FlagSSHKeyfile:         sshKeyfile,
		FlagVMSSHKeyfile:       vmSSHKeyfile,
		FlagSSHJumpHostAddr:    sshJumpHostAddr,
		FlagSSHJumpHostUser:    sshJumpHostUser,
		FlagSSHJumpHostKeyfile: sshJumpHostKeyfile,
		FlagSSHJumpHostPort:    sshJumpHostPort,
		FlagDebug:              debug,
		FlagCacheDir:           cacheDir,
		FlagAgeDir:             ageDir,
		FlagShowIcons:          showIconsPtr,
	}
}

// addPersistentFlags adds all the persistent flags to the root command
func addPersistentFlags(cmd *cobra.Command) {
	// Bootstrap flags
	cmd.PersistentFlags().StringP("config", "c", "", "Path to YAML config file")
	cmd.PersistentFlags().StringP("profile", "p", "", "Connection profile to use (overrides default_profile)")
	cmd.PersistentFlags().BoolP("no-cache", "n", false, "Disable caching")
	cmd.PersistentFlags().BoolP("version", "v", false, "Show version information")
	cmd.PersistentFlags().BoolP("config-wizard", "w", false, "Launch interactive config wizard and exit")
	cmd.PersistentFlags().Bool("list-profiles", false, "List available connection profiles/groups and exit")

	// Config flags
	cmd.PersistentFlags().String("addr", "", "Proxmox API URL")
	cmd.PersistentFlags().String("user", "", "Proxmox username")
	cmd.PersistentFlags().String("password", "", "Proxmox password")
	cmd.PersistentFlags().String("token-id", "", "Proxmox API token ID")
	cmd.PersistentFlags().String("token-secret", "", "Proxmox API token secret")
	cmd.PersistentFlags().String("realm", "", "Proxmox realm")
	cmd.PersistentFlags().Bool("insecure", false, "Skip TLS verification")
	cmd.PersistentFlags().String("api-path", "", "Proxmox API path")
	cmd.PersistentFlags().String("ssh-user", "", "SSH username")
	cmd.PersistentFlags().String("vm-ssh-user", "", "QEMU VM SSH username (defaults to ssh-user)")
	cmd.PersistentFlags().String("ssh-keyfile", "", "SSH private key file path")
	cmd.PersistentFlags().String("vm-ssh-keyfile", "", "SSH private key file path for QEMU VM connections (defaults to ssh-keyfile)")
	cmd.PersistentFlags().String("ssh-jumphost-addr", "", "SSH jump host address")
	cmd.PersistentFlags().String("ssh-jumphost-user", "", "SSH jump host user")
	cmd.PersistentFlags().String("ssh-jumphost-keyfile", "", "SSH jump host identity file")
	cmd.PersistentFlags().Int("ssh-jumphost-port", 0, "SSH jump host port")
	cmd.PersistentFlags().Bool("debug", false, "Enable debug logging")
	cmd.PersistentFlags().String("cache-dir", "", "Cache directory path")
	cmd.PersistentFlags().String("age-dir", "", "Age key directory path")
	cmd.PersistentFlags().Bool("show-icons", true, "Show icons/emojis in UI (env: PVETUI_SHOW_ICONS)")
	cmd.PersistentFlags().String("startup-page", "", "Initial TUI view: nodes, guests, tasks, storage")

	// Bind flags to environment variables
	viper.SetEnvPrefix("PVETUI")
	viper.AutomaticEnv()

	// Bind each flag to its corresponding environment variable
	if err := viper.BindPFlag("addr", cmd.PersistentFlags().Lookup("addr")); err != nil {
		panic(fmt.Sprintf("failed to bind addr flag: %v", err))
	}
	if err := viper.BindPFlag("user", cmd.PersistentFlags().Lookup("user")); err != nil {
		panic(fmt.Sprintf("failed to bind user flag: %v", err))
	}
	if err := viper.BindPFlag("password", cmd.PersistentFlags().Lookup("password")); err != nil {
		panic(fmt.Sprintf("failed to bind password flag: %v", err))
	}
	if err := viper.BindPFlag("token_id", cmd.PersistentFlags().Lookup("token-id")); err != nil {
		panic(fmt.Sprintf("failed to bind token_id flag: %v", err))
	}
	if err := viper.BindPFlag("token_secret", cmd.PersistentFlags().Lookup("token-secret")); err != nil {
		panic(fmt.Sprintf("failed to bind token_secret flag: %v", err))
	}
	if err := viper.BindPFlag("realm", cmd.PersistentFlags().Lookup("realm")); err != nil {
		panic(fmt.Sprintf("failed to bind realm flag: %v", err))
	}
	if err := viper.BindPFlag("insecure", cmd.PersistentFlags().Lookup("insecure")); err != nil {
		panic(fmt.Sprintf("failed to bind insecure flag: %v", err))
	}
	if err := viper.BindPFlag("api_path", cmd.PersistentFlags().Lookup("api-path")); err != nil {
		panic(fmt.Sprintf("failed to bind api_path flag: %v", err))
	}
	if err := viper.BindPFlag("ssh_user", cmd.PersistentFlags().Lookup("ssh-user")); err != nil {
		panic(fmt.Sprintf("failed to bind ssh_user flag: %v", err))
	}
	if err := viper.BindPFlag("vm_ssh_user", cmd.PersistentFlags().Lookup("vm-ssh-user")); err != nil {
		panic(fmt.Sprintf("failed to bind vm_ssh_user flag: %v", err))
	}
	if err := viper.BindPFlag("ssh_keyfile", cmd.PersistentFlags().Lookup("ssh-keyfile")); err != nil {
		panic(fmt.Sprintf("failed to bind ssh_keyfile flag: %v", err))
	}
	if err := viper.BindPFlag("vm_ssh_keyfile", cmd.PersistentFlags().Lookup("vm-ssh-keyfile")); err != nil {
		panic(fmt.Sprintf("failed to bind vm_ssh_keyfile flag: %v", err))
	}
	if err := viper.BindPFlag("ssh_jumphost_addr", cmd.PersistentFlags().Lookup("ssh-jumphost-addr")); err != nil {
		panic(fmt.Sprintf("failed to bind ssh_jumphost_addr flag: %v", err))
	}
	if err := viper.BindPFlag("ssh_jumphost_user", cmd.PersistentFlags().Lookup("ssh-jumphost-user")); err != nil {
		panic(fmt.Sprintf("failed to bind ssh_jumphost_user flag: %v", err))
	}
	if err := viper.BindPFlag("ssh_jumphost_keyfile", cmd.PersistentFlags().Lookup("ssh-jumphost-keyfile")); err != nil {
		panic(fmt.Sprintf("failed to bind ssh_jumphost_keyfile flag: %v", err))
	}
	if err := viper.BindPFlag("ssh_jumphost_port", cmd.PersistentFlags().Lookup("ssh-jumphost-port")); err != nil {
		panic(fmt.Sprintf("failed to bind ssh_jumphost_port flag: %v", err))
	}
	if err := viper.BindPFlag("debug", cmd.PersistentFlags().Lookup("debug")); err != nil {
		panic(fmt.Sprintf("failed to bind debug flag: %v", err))
	}
	if err := viper.BindPFlag("cache_dir", cmd.PersistentFlags().Lookup("cache-dir")); err != nil {
		panic(fmt.Sprintf("failed to bind cache_dir flag: %v", err))
	}
	if err := viper.BindPFlag("age_dir", cmd.PersistentFlags().Lookup("age-dir")); err != nil {
		panic(fmt.Sprintf("failed to bind age_dir flag: %v", err))
	}
}
