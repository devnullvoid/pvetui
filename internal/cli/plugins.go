package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func newPluginCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "plugin", Short: "Manage and run external plugins"}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List installed external plugin manifests",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir := extensions.Directory()
			manifests, invalid, err := extensions.Discover(dir)
			if err != nil {
				return err
			}
			for _, issue := range invalid {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %q\n", issue.Error())
			}
			if getOutputFormat(cmd) == outputJSON {
				return writeJSON(cmd.OutOrStdout(), manifests, "  ")
			}
			for _, manifest := range manifests {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%q\n", manifest.ID, manifest.Name); err != nil {
					return fmt.Errorf("write plugin list: %w", err)
				}
			}
			return nil
		},
	})
	cmd.PersistentFlags().String("registry", "", "HTTPS plugin registry index (overrides PVETUI_PLUGIN_REGISTRY)")
	cmd.AddCommand(newPluginRunCmd(), newPluginSearchCmd(), newPluginInstallCmd(), newPluginInstallBundleCmd(), newPluginUpdateCmd(), newPluginRemoveCmd())
	return cmd
}

func newPluginRunCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "run PLUGIN ACTION",
		Short:             "Run an installed plugin action",
		Args:              cobra.ExactArgs(2),
		RunE:              runPluginAction,
		ValidArgsFunction: completePluginRun,
	}
	cmd.Flags().String("node", "", "Proxmox node for a node action or guest lookup")
	cmd.Flags().String("guest", "", "Guest ID or exact name for a guest action")
	cmd.Flags().String("type", "", "Limit guest selection to qemu or lxc")
	cmd.Flags().StringArray("set", nil, "Plugin input as key=value (repeatable)")
	return cmd
}

func completePluginRun(_ *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	var values []string
	switch len(args) {
	case 0:
		manifests, _, err := extensions.Discover(extensions.Directory())
		if err != nil {
			return nil, directive
		}
		for _, manifest := range manifests {
			if strings.HasPrefix(manifest.ID, prefix) {
				values = append(values, manifest.ID+"\t"+extensions.PlainText(manifest.Name))
			}
		}
	case 1:
		dir, err := extensions.PackageDir(args[0])
		if err != nil {
			return nil, directive
		}
		manifest, err := extensions.ReadManifest(dir)
		if err != nil {
			return nil, directive
		}
		for _, action := range manifest.Actions {
			if !action.StructuredResult && strings.HasPrefix(action.ID, prefix) {
				values = append(values, action.ID+"\t"+extensions.PlainText(action.Label))
			}
		}
	}
	return values, directive
}

func runPluginAction(cmd *cobra.Command, args []string) error {
	dir, err := extensions.PackageDir(args[0])
	if err != nil {
		return err
	}
	manifest, err := extensions.ReadManifest(dir)
	if err != nil {
		return err
	}
	action, err := manifest.FindAction(args[1])
	if err != nil {
		return err
	}
	if action.StructuredResult {
		return fmt.Errorf("action %q requires its dedicated CLI command", action.ID)
	}
	session, err := initCLISession(cmd)
	if err != nil || session == nil {
		return err
	}
	if !extensions.Enabled(session.cfg.Plugins.Enabled, manifest.ID) {
		return fmt.Errorf("enable %s in plugins.enabled before running it", manifest.ID)
	}

	ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
	defer cancel()
	input, err := pluginInput(ctx, cmd, session, action)
	if err != nil {
		return err
	}
	if err := input.ReadLegacyProfiles(session.cfg, action); err != nil {
		return err
	}
	rawValues, _ := cmd.Flags().GetStringArray("set")
	input.Values = make(map[string]string, len(rawValues))
	for _, assignment := range rawValues {
		id, value, ok := strings.Cut(assignment, "=")
		if !ok {
			return fmt.Errorf("plugin input must use key=value")
		}
		if _, exists := input.Values[id]; exists {
			return fmt.Errorf("plugin input %q was provided twice", id)
		}
		input.Values[id] = value
	}
	commandHost := extensions.CommandHost{Config: session.cfg, ProfileClient: func(profile string) (*api.Client, error) {
		return session.clientForVM(&api.VM{SourceProfile: profile})
	}}
	if action.NeedsTargetExecution() {
		client, err := session.clientForVM(&api.VM{SourceProfile: input.SourceProfile})
		if err != nil {
			return err
		}
		if client == nil {
			return fmt.Errorf("command host connection unavailable")
		}
		commandHost.Client = client
		if input.Guest == nil || input.Guest.Type == api.VMTypeLXC {
			node, err := session.findGuestNode(&api.VM{Node: input.Node, SourceProfile: input.SourceProfile})
			if err != nil {
				return err
			}
			if !node.Online {
				return fmt.Errorf("node %q is offline", input.Node)
			}
			commandHost.Address = node.IP
		}
	}
	runCtx := ctx
	if action.LocalTools {
		var stop func()
		runCtx, stop = signal.NotifyContext(cmd.Context(), os.Interrupt)
		defer stop()
	}
	if action.OpensLocalTerminal() {
		commandHost.LocalTerminal = func(ctx context.Context, request extensions.LocalTerminalRequest) (extensions.LocalTerminalResult, error) {
			return extensions.RunLocalTerminal(ctx, request, os.Stdin, cmd.ErrOrStderr())
		}
	}
	if action.OpensTargetTerminal() {
		runCtx = cmd.Context()
		commandHost.Terminal = func(ctx context.Context, command string) error {
			if !term.IsTerminal(int(os.Stdin.Fd())) {
				return fmt.Errorf("interactive target execution requires a terminal on stdin")
			}
			return extensions.RunTargetTerminal(ctx, session.cfg, input, commandHost.Address, command, cmd.ErrOrStderr())
		}
	} else if action.NeedsTargetExecution() {
		var finish context.CancelFunc
		runCtx, finish = context.WithTimeout(cmd.Context(), 40*time.Second)
		defer finish()
	}
	table, err := extensions.RunTable(runCtx, dir, action, input, func(message string) {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), extensions.PlainText(message))
	}, commandHost, nil)
	if err != nil {
		return err
	}
	if getOutputFormat(cmd) != outputTable {
		if err := writeJSON(cmd.OutOrStdout(), table, "  "); err != nil {
			return err
		}
		return pluginCommandStatus(table)
	}
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	for i, heading := range table.Columns {
		table.Columns[i] = extensions.PlainText(heading)
	}
	_, _ = fmt.Fprintln(writer, strings.Join(table.Columns, "\t"))
	for _, row := range table.Rows {
		for i, value := range row {
			row[i] = table.CellText(i, value)
		}
		_, _ = fmt.Fprintln(writer, strings.Join(row, "\t"))
	}
	if err := writer.Flush(); err != nil {
		return fmt.Errorf("write plugin table: %w", err)
	}
	return pluginCommandStatus(table)
}

func pluginCommandStatus(table extensions.Table) error {
	if table.CommandFailed {
		return fmt.Errorf("plugin action failed")
	}
	return nil
}

func pluginInput(ctx context.Context, cmd *cobra.Command, session *cliSession, action extensions.Action) (extensions.Input, error) {
	profile := session.cfg.ActiveProfile
	name, _ := cmd.Flags().GetString("node")
	guest, _ := cmd.Flags().GetString("guest")
	if strings.ContainsAny(name, "/\\?#%") || name == "." || name == ".." {
		return extensions.Input{}, fmt.Errorf("invalid Proxmox node name %q", name)
	}

	switch action.Scope {
	case "global":
		if name != "" || guest != "" || cmd.Flags().Changed("type") {
			return extensions.Input{}, fmt.Errorf("global action does not accept a target")
		}
		input := extensions.TargetInput(profile, nil, nil, action)
		if action.ClusterInventory {
			nodes, err := session.getNodes(ctx)
			if err != nil {
				return extensions.Input{}, fmt.Errorf("read plugin node inventory: %w", err)
			}
			guests, err := session.getVMs(ctx)
			if err != nil {
				return extensions.Input{}, fmt.Errorf("read plugin guest inventory: %w", err)
			}
			input.Inventory = extensions.ProjectInventory(session.cfg, nodes, guests)
		}
		return input, nil
	case "guest":
		if guest == "" {
			return extensions.Input{}, fmt.Errorf("--guest is required for a guest action")
		}
		if name != "" {
			if _, err := session.clientForGuestNode(ctx, name); err != nil {
				return extensions.Input{}, err
			}
		}
		vm, err := resolveGuestTarget(ctx, cmd, session, guest, false)
		if err != nil {
			return extensions.Input{}, err
		}
		if action.GuestType != "" && vm.Type != action.GuestType {
			return extensions.Input{}, fmt.Errorf("action requires a %s guest", action.GuestType)
		}
		return extensions.TargetInput(profile, nil, vm, action), nil
	case "node":
		if name == "" || guest != "" || cmd.Flags().Changed("type") {
			return extensions.Input{}, fmt.Errorf("node action requires --node and accepts no guest target")
		}
		client, err := session.clientForGuestNode(ctx, name)
		if err != nil {
			return extensions.Input{}, err
		}
		node := &api.Node{Name: name}
		if session.group != nil {
			for _, pc := range session.group.GetConnectedClients() {
				if pc.Client == client {
					profile = pc.ProfileName
					break
				}
			}
		}
		if action.NeedsNodeGuests() {
			node.VMs, err = client.ListNodeGuestsContext(ctx, name)
			if err != nil {
				return extensions.Input{}, fmt.Errorf("list guests for %q: %w", name, err)
			}
		}
		input := extensions.TargetInput(profile, node, nil, action)
		input.ReadGuestAgentStatuses(ctx, client, action)
		return input, nil
	default:
		return extensions.Input{}, fmt.Errorf("unsupported action scope %q", action.Scope)
	}
}
