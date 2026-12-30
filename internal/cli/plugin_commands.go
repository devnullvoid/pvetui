package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/pkg/api"
	"github.com/spf13/cobra"
)

func registerPluginCommands(root *cobra.Command, cfg *config.Config, dir string) {
	manifests, _, _ := extensions.Discover(dir)
	for _, manifest := range manifests {
		spec := manifest.CLI
		if spec == nil || !extensions.Enabled(cfg.Plugins.Enabled, manifest.ID) {
			continue
		}
		namespace := &cobra.Command{Use: spec.Name, Aliases: spec.Aliases, Short: extensions.PlainText(spec.Summary)}
		if cliCommandCollision(root, append([]string{spec.Name}, spec.Aliases...)) ||
			slices.ContainsFunc(spec.Commands, func(command extensions.CLICommand) bool {
				return slices.ContainsFunc(command.Flags, func(flag extensions.CLIFlag) bool {
					return root.PersistentFlags().Lookup(flag.Name) != nil
				})
			}) {
			continue
		}
		for _, sub := range spec.Commands {
			action, _ := manifest.FindAction(sub.Action)
			cmd := pluginCLICommand(filepath.Join(dir, manifest.ID), sub, action, cfg)
			// Temporary execution adapters until deploy workflows can use host operations.
			if manifest.ID == communityScriptsPluginID && sub.Action == "cli" {
				switch sub.Name {
				case "install":
					cmd.RunE = runCommunityScriptsInstall
				}
			}
			namespace.AddCommand(cmd)
		}
		root.AddCommand(namespace)
		namespace.ValidArgsFunction = completeCommandAliases
	}
}

func cliCommandCollision(parent *cobra.Command, names []string) bool {
	for _, name := range names {
		if name == "help" || name == "completion" {
			return true
		}
		for _, command := range parent.Commands() {
			if command.Name() == name || command.HasAlias(name) {
				return true
			}
		}
	}
	return false
}

func pluginCLICommand(dir string, spec extensions.CLICommand, action extensions.Action, cfg *config.Config) *cobra.Command {
	use := spec.Name
	for _, argument := range spec.Arguments {
		use += " <" + argument + ">"
	}
	cmd := &cobra.Command{
		Use: use, Aliases: spec.Aliases, Short: extensions.PlainText(spec.Summary), Args: cobra.ExactArgs(len(spec.Arguments)),
		RunE: func(cmd *cobra.Command, args []string) error {
			applyConfiguredOutputFormat(cmd, cfg)
			var result extensions.CLIResult
			request := extensions.CLIRequest{Command: spec.Name, Args: args, Flags: make(map[string][]string)}
			for _, flag := range spec.Flags {
				if !cmd.Flags().Changed(flag.Name) {
					continue
				}
				if flag.Type == "strings" {
					request.Flags[flag.Name], _ = cmd.Flags().GetStringArray(flag.Name)
				} else {
					request.Flags[flag.Name] = []string{cmd.Flags().Lookup(flag.Name).Value.String()}
				}
			}
			if spec.TargetGuestType != "" {
				target, err := resolvePluginCLITarget(cmd, spec.TargetGuestType, filepath.Base(dir))
				if err != nil {
					return printError(err)
				}
				if target == nil {
					return nil
				}
				request.Target = target
			}
			err := extensions.Run(cmd.Context(), dir, action, request, &result)
			if err != nil {
				return printError(err)
			}
			if getOutputFormat(cmd) != outputTable {
				return writeJSON(cmd.OutOrStdout(), result.JSON, "  ")
			}
			if result.Message != "" {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), extensions.PlainText(result.Message))
				return err
			}
			printTable(result.Columns, result.Rows)
			return nil
		},
	}
	for _, flag := range spec.Flags {
		switch flag.Type {
		case "string":
			cmd.Flags().String(flag.Name, "", extensions.PlainText(flag.Help))
		case "strings":
			cmd.Flags().StringArray(flag.Name, nil, extensions.PlainText(flag.Help))
		case "boolean":
			cmd.Flags().Bool(flag.Name, false, extensions.PlainText(flag.Help))
		}
		if flag.Completion == "guest" {
			_ = cmd.RegisterFlagCompletionFunc(flag.Name, func(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
				return completeGuestTargets(cmd, nil, prefix)
			})
		}
	}
	cmd.ValidArgsFunction = func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		if !spec.Complete || len(args) >= len(spec.Arguments) {
			return nil, directive
		}
		var result extensions.CLIResult
		request := extensions.CLIRequest{Command: spec.Name, Args: args, Complete: true, Prefix: prefix}
		if err := extensions.Run(cmd.Context(), dir, action, request, &result); err != nil {
			return nil, directive
		}
		var candidates []string
		for _, candidate := range result.Candidates {
			value, description, _ := strings.Cut(candidate, "\t")
			if value == "" || extensions.PlainText(value) != value || !strings.HasPrefix(strings.ToLower(value), strings.ToLower(prefix)) {
				continue
			}
			candidates = append(candidates, value+"\t"+extensions.PlainText(description))
		}
		return candidates, directive
	}
	return cmd
}

// Before Cobra dispatch, read only the settings needed to discover enabled packages.
func pluginRegistrationConfig(args []string) *config.Config {
	path, _ := config.FindDefaultConfigPath()
	cfg := config.NewConfig()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		switch {
		case (arg == "--config" || arg == "-c") && i+1 < len(args):
			i++
			path = args[i]
		case strings.HasPrefix(arg, "--config="):
			path = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-c") && len(arg) > 2 && !strings.HasPrefix(arg, "--"):
			path = strings.TrimPrefix(arg[2:], "=")
		case arg == "--age-dir" && i+1 < len(args):
			i++
			cfg.AgeDir = args[i]
		case strings.HasPrefix(arg, "--age-dir="):
			cfg.AgeDir = strings.TrimPrefix(arg, "--age-dir=")
		}
	}
	if path == "" || cfg.MergeWithFile(path) != nil {
		return config.NewConfig()
	}
	return cfg
}

// Cobra suggests canonical subcommand names. Add aliases at the same command level.
func completeCommandAliases(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	var names []string
	if len(args) == 0 {
		for _, child := range cmd.Commands() {
			if !child.IsAvailableCommand() {
				continue
			}
			for _, alias := range child.Aliases {
				if strings.HasPrefix(alias, prefix) {
					names = append(names, cobra.CompletionWithDesc(alias, child.Short))
				}
			}
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

func resolvePluginCLITarget(cmd *cobra.Command, guestType, packageID string) (*extensions.CLITarget, error) {
	session, err := initCLISession(cmd)
	if err != nil || session == nil {
		return nil, err
	}
	if !extensions.Enabled(session.cfg.Plugins.Enabled, packageID) {
		return nil, fmt.Errorf("plugin %q is not enabled", packageID)
	}
	nodeName, _ := cmd.Flags().GetString("node")
	guestName, _ := cmd.Flags().GetString("guest")
	node, guest, guestOut, err := resolvePluginNodeOrGuest(cmd.Context(), session, nodeName, guestName, guestType)
	if err != nil {
		return nil, err
	}
	target := &extensions.CLITarget{Node: node.Name, Host: node.IP, Profile: node.SourceProfile}
	if target.Host == "" {
		target.Host = node.Name
	}
	if target.Profile == "" {
		target.Profile = session.cfg.ActiveProfile
	}
	target.SSHUser, _ = session.resolveNodeSSHCreds(node)
	if guest != nil {
		target.SSHUser, _, _ = session.resolveSSHCreds(guest)
		target.GuestID, target.GuestName, target.GuestType = guest.ID, guest.Name, guest.Type
		target.Guest, err = json.Marshal(guestOut)
		if err != nil {
			return nil, err
		}
	}
	target.ConfigDir, err = filepath.Abs(filepath.Dir(config.GetDefaultConfigPath()))
	if err != nil {
		return nil, err
	}
	// Legacy defaults stay scoped to the plugin that owns their migration.
	if packageID == communityScriptsPluginID {
		target.LegacyDefaults, err = json.Marshal(session.cfg.ResolveCommunityScriptDefaults(target.Profile))
	}
	return target, err
}

func resolvePluginNodeOrGuest(ctx context.Context, session *cliSession, nodeName, guestTarget, guestType string) (*api.Node, *api.VM, *guestOutput, error) {
	if guestTarget != "" && strings.TrimSpace(nodeName) != "" {
		return nil, nil, nil, fmt.Errorf("--node and --guest are mutually exclusive")
	}

	var guest *api.VM
	var guestOut *guestOutput
	if guestTarget != "" {
		targetCmd := &cobra.Command{}
		targetCmd.Flags().String("type", guestType, "")
		_ = targetCmd.Flags().Set("type", guestType)
		vm, err := resolveGuestTarget(ctx, targetCmd, session, guestTarget, false)
		if err != nil {
			return nil, nil, nil, err
		}
		guestID := vm.ID
		if vm.Type != guestType {
			return nil, nil, nil, fmt.Errorf("guest %d is type %q; this action requires %s", guestID, vm.Type, guestType)
		}
		if vm.Status != "running" {
			return nil, nil, nil, fmt.Errorf("guest %d is not running (status: %s)", guestID, vm.Status)
		}
		guest = vm
		nodeName = vm.Node
		out := vmToGuestOutput(vm)
		guestOut = &out
	}

	if strings.TrimSpace(nodeName) == "" {
		return nil, nil, nil, fmt.Errorf("target required: pass --node <node> or --guest <id-or-name>")
	}

	var node *api.Node
	var err error
	if guest != nil {
		node, err = session.findGuestNode(guest)
	} else {
		node, err = session.findNodeByName(ctx, nodeName)
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if !node.Online {
		return nil, nil, nil, fmt.Errorf("node %q is offline", nodeName)
	}

	return node, guest, guestOut, nil
}
