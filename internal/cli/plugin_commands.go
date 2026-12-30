package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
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
				case "plan":
					cmd.RunE = runCommunityScriptsPlan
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
