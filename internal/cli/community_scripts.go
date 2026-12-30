package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/config"
	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/pkg/api"
)

const communityScriptsPluginID = core.PluginID

type communityScriptOutput = core.ScriptOutput

type communityScriptInstallOutput struct {
	Node           string                `json:"node"`
	Host           string                `json:"host"`
	SSHUser        string                `json:"ssh_user"`
	ExitCode       int                   `json:"exit_code"`
	NonInteractive bool                  `json:"non_interactive"`
	Env            []core.EnvOverride    `json:"env,omitempty"`
	Script         communityScriptOutput `json:"script"`
	Guest          *guestOutput          `json:"guest,omitempty"`
	CreatedGuests  []guestOutput         `json:"created_guests,omitempty"`
	Warnings       []string              `json:"warnings,omitempty"`
}

type communityScriptPlanOutput struct {
	Node           string                `json:"node"`
	Host           string                `json:"host"`
	SSHUser        string                `json:"ssh_user"`
	NonInteractive bool                  `json:"non_interactive"`
	Env            []core.EnvOverride    `json:"env,omitempty"`
	RemoteCommand  string                `json:"remote_command"`
	Script         communityScriptOutput `json:"script"`
	Guest          *guestOutput          `json:"guest,omitempty"`
}

func runCommunityScriptsPlan(cmd *cobra.Command, args []string) error {
	plan, err := buildCommunityScriptPlan(cmd, args[0])
	if err != nil {
		return printError(err)
	}
	if plan == nil {
		return nil
	}

	if getOutputFormat(cmd) == outputTable {
		printCommunityScriptPlanTable(*plan)
		return nil
	}

	return printJSON(plan)
}

func runCommunityScriptsInstall(cmd *cobra.Command, args []string) error {
	session, err := initCLISession(cmd)
	if err != nil {
		return printError(err)
	}
	if session == nil {
		return nil
	}
	if err := ensureCommunityScriptsEnabled(session); err != nil {
		return printError(err)
	}

	nodeName, _ := cmd.Flags().GetString("node")
	guestTarget, _ := cmd.Flags().GetString("guest")
	skipURLCheck, _ := cmd.Flags().GetBool("skip-url-check")
	env, err := parseCommunityScriptEnvFlags(cmd)
	if err != nil {
		return printError(err)
	}
	nonInteractive := communityScriptNonInteractive(cmd)

	script, err := communityScriptCatalogLookup(cmd.Context(), "resolve", args[0], skipURLCheck)
	if err != nil {
		return printError(err)
	}
	if guestTarget != "" && !script.SupportsGuestInstall() {
		return printError(fmt.Errorf("script %q is not a tools/addon script and cannot be installed into an existing LXC", script.Slug))
	}
	if core.IsScriptPath(args[0]) {
		fmt.Fprintln(os.Stderr, "Explicit script path: file exists, but upstream install status was not checked.")
	}

	ctx := context.Background()
	node, guest, guestOut, err := resolveCommunityScriptTarget(ctx, session, nodeName, guestTarget)
	if err != nil {
		return printError(err)
	}
	env, preset, err := communityScriptInstallSettings(cmd, session.cfg, node.SourceProfile, script, guestTarget, env)
	if err != nil {
		return printError(err)
	}

	var sshUser string
	var sshKeyfile string
	var jumpHost config.SSHJumpHost
	if guest != nil {
		sshUser, sshKeyfile, jumpHost = session.resolveSSHCreds(guest)
	} else {
		sshUser, jumpHost = session.resolveNodeSSHCreds(node)
		sshKeyfile = session.resolveNodeSSHKeyfile(node)
	}
	if sshUser == "" {
		return printError(fmt.Errorf("SSH user not configured; set ssh_user in config or use --ssh-user"))
	}

	host := node.IP
	if host == "" {
		host = node.Name
	}

	var warnings []string
	beforeVMs, beforeErr := session.getVMs(ctx)
	if beforeErr != nil {
		warnings = append(warnings, fmt.Sprintf("could not snapshot guests before install: %v", beforeErr))
	}

	if guest != nil {
		fmt.Fprintf(os.Stderr, "Installing %s in LXC %d on node %s (%s) as %s...\n", script.Slug, guest.ID, node.Name, host, sshUser)
	} else {
		fmt.Fprintf(os.Stderr, "Installing %s on node %s (%s) as %s...\n", script.Slug, node.Name, host, sshUser)
	}

	var installStdin io.Reader = os.Stdin
	if nonInteractive {
		installStdin = nil
	}

	installOptions := core.InstallOptions{
		User:           sshUser,
		Host:           host,
		Keyfile:        sshKeyfile,
		JumpHost:       jumpHost,
		Script:         script,
		Env:            env,
		NonInteractive: nonInteractive,
		Preset:         preset,
		Stdin:          installStdin,
		Stdout:         os.Stderr,
		Stderr:         os.Stderr,
	}
	var exitCode int
	if guest != nil {
		exitCode, err = core.InstallScriptInLXCWithOptions(ctx, installOptions, guest.ID)
	} else {
		exitCode, err = core.InstallScriptWithOptions(ctx, installOptions)
	}

	createdGuests := []guestOutput(nil)
	if err == nil && beforeErr == nil && guest == nil {
		if cacheErr := session.clearNodeInventoryCache(ctx, node.Name); cacheErr != nil {
			warnings = append(warnings, fmt.Sprintf("could not clear guest inventory cache after install: %v", cacheErr))
		}

		afterVMs, afterErr := session.getVMs(ctx)
		if afterErr != nil {
			warnings = append(warnings, fmt.Sprintf("could not refresh guests after install: %v", afterErr))
		} else {
			createdGuests = detectCreatedGuests(beforeVMs, afterVMs, node.Name)
		}
	}

	out := communityScriptInstallOutput{
		Node:           node.Name,
		Host:           host,
		SSHUser:        sshUser,
		ExitCode:       exitCode,
		NonInteractive: nonInteractive,
		Env:            redactCommunityScriptEnv(env),
		Script:         communityScriptToOutput(script),
		Guest:          guestOut,
		CreatedGuests:  createdGuests,
		Warnings:       warnings,
	}

	if err != nil {
		_ = printInstallResult(cmd, out)
		return printError(fmt.Errorf("community script install failed: %w", err))
	}

	return printInstallResult(cmd, out)
}

func buildCommunityScriptPlan(cmd *cobra.Command, nameOrSlug string) (*communityScriptPlanOutput, error) {
	session, err := initCLISession(cmd)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, nil
	}
	if err := ensureCommunityScriptsEnabled(session); err != nil {
		return nil, err
	}

	nodeName, _ := cmd.Flags().GetString("node")
	guestTarget, _ := cmd.Flags().GetString("guest")
	env, err := parseCommunityScriptEnvFlags(cmd)
	if err != nil {
		return nil, err
	}

	script, err := communityScriptCatalogLookup(cmd.Context(), "resolve", nameOrSlug, !core.IsScriptPath(nameOrSlug))
	if err != nil {
		return nil, err
	}
	if err := core.ValidateCatalogInstall(script); err != nil {
		return nil, err
	}
	if guestTarget != "" && !script.SupportsGuestInstall() {
		return nil, fmt.Errorf("script %q is not a tools/addon script and cannot be installed into an existing LXC", script.Slug)
	}

	ctx := context.Background()
	node, guest, guestOut, err := resolveCommunityScriptTarget(ctx, session, nodeName, guestTarget)
	if err != nil {
		return nil, err
	}

	var sshUser string
	if guest != nil {
		sshUser, _, _ = session.resolveSSHCreds(guest)
	} else {
		sshUser, _ = session.resolveNodeSSHCreds(node)
	}
	if sshUser == "" {
		return nil, fmt.Errorf("SSH user not configured; set ssh_user in config or use --ssh-user")
	}

	host := node.IP
	if host == "" {
		host = node.Name
	}

	nonInteractive := communityScriptNonInteractive(cmd)
	env, preset, err := communityScriptInstallSettings(cmd, session.cfg, node.SourceProfile, script, guestTarget, env)
	if err != nil {
		return nil, err
	}
	redactedEnv := redactCommunityScriptEnv(env)

	plan := core.CatalogPlan{User: sshUser, Script: script, Env: redactedEnv, Preset: preset, NonInteractive: nonInteractive}
	if guest != nil {
		plan.GuestID = guest.ID
	}
	result, err := runCommunityScriptCatalog(cmd.Context(), core.CatalogRequest{Mode: "plan", Plan: &plan})
	if err != nil {
		return nil, err
	}

	return &communityScriptPlanOutput{
		Node:           node.Name,
		Host:           host,
		SSHUser:        sshUser,
		NonInteractive: nonInteractive,
		Env:            redactedEnv,
		RemoteCommand:  result.RemoteCommand,
		Script:         communityScriptToOutput(script),
		Guest:          guestOut,
	}, nil
}

func printInstallResult(cmd *cobra.Command, out communityScriptInstallOutput) error {
	if getOutputFormat(cmd) == outputTable {
		printTable([]string{"FIELD", "VALUE"}, [][]string{
			{"Node", out.Node},
			{"Host", out.Host},
			{"SSH User", out.SSHUser},
			{"Script", out.Script.Slug},
			{"Guest", formatOptionalGuest(out.Guest)},
			{"Non-interactive", fmt.Sprintf("%t", out.NonInteractive)},
			{"Overrides", formatCommunityScriptEnv(out.Env)},
			{"Created Guests", formatGuestOutputs(out.CreatedGuests)},
			{"Warnings", strings.Join(out.Warnings, "; ")},
			{"Exit Code", fmt.Sprintf("%d", out.ExitCode)},
		})
		return nil
	}

	return printJSON(out)
}

func printCommunityScriptPlanTable(plan communityScriptPlanOutput) {
	printTable([]string{"FIELD", "VALUE"}, [][]string{
		{"Node", plan.Node},
		{"Host", plan.Host},
		{"SSH User", plan.SSHUser},
		{"Script", plan.Script.Slug},
		{"Script URL", plan.Script.ScriptURL},
		{"Guest", formatOptionalGuest(plan.Guest)},
		{"Non-interactive", fmt.Sprintf("%t", plan.NonInteractive)},
		{"Overrides", formatCommunityScriptEnv(plan.Env)},
		{"Remote Command", plan.RemoteCommand},
	})
}

func parseCommunityScriptEnvFlags(cmd *cobra.Command) ([]core.EnvOverride, error) {
	rawOverrides, _ := cmd.Flags().GetStringArray("set")
	overrides := make([]core.EnvOverride, 0, len(rawOverrides))

	seen := map[string]struct{}{}
	for _, raw := range rawOverrides {
		override, err := core.ParseEnvOverride(raw)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[override.Name]; exists {
			return nil, fmt.Errorf("duplicate community script override %q", override.Name)
		}
		seen[override.Name] = struct{}{}
		overrides = append(overrides, override)
	}

	return overrides, nil
}

func communityScriptNonInteractive(cmd *cobra.Command) bool {
	yes, _ := cmd.Flags().GetBool("yes")
	nonInteractive, _ := cmd.Flags().GetBool("non-interactive")

	return yes || nonInteractive
}

func communityScriptInstallSettings(cmd *cobra.Command, cfg *config.Config, source string, script core.Script, guestTarget string, env []core.EnvOverride) ([]core.EnvOverride, string, error) {
	preset, err := communityScriptPreset(cmd, script, guestTarget)
	ignore, _ := cmd.Flags().GetBool("ignore-profile-defaults")
	if err != nil || ignore || preset == "mydefaults" || guestTarget != "" || core.UnattendedPreset(script, false) != "generated" {
		return env, preset, err
	}
	settings, err := core.LoadProfileDefaults(cfg, source)
	if err != nil {
		return nil, "", err
	}
	env, configured, err := core.ProfileInstallEnv(settings, env)
	if configured && preset == "" {
		preset = "default"
	}
	return env, preset, err
}

func communityScriptPreset(cmd *cobra.Command, script core.Script, guestTarget string) (string, error) {
	hostDefaults, _ := cmd.Flags().GetBool("host-defaults")
	unattended := communityScriptNonInteractive(cmd)
	if hostDefaults && (!unattended || guestTarget != "" || core.UnattendedPreset(script, true) != "mydefaults") {
		return "", fmt.Errorf("--host-defaults requires an unattended LXC install on the node")
	}
	if unattended {
		return core.UnattendedPreset(script, hostDefaults), nil
	}
	return "", nil
}

func resolveCommunityScriptTarget(ctx context.Context, session *cliSession, nodeName string, guestTarget string) (*api.Node, *api.VM, *guestOutput, error) {
	if guestTarget != "" && strings.TrimSpace(nodeName) != "" {
		return nil, nil, nil, fmt.Errorf("--node and --guest are mutually exclusive")
	}

	var guest *api.VM
	var guestOut *guestOutput
	if guestTarget != "" {
		targetCmd := &cobra.Command{}
		targetCmd.Flags().String("type", api.VMTypeLXC, "")
		_ = targetCmd.Flags().Set("type", api.VMTypeLXC)
		vm, err := resolveGuestTarget(ctx, targetCmd, session, guestTarget, false)
		if err != nil {
			return nil, nil, nil, err
		}
		guestID := vm.ID
		if vm.Type != api.VMTypeLXC {
			return nil, nil, nil, fmt.Errorf("guest %d is type %q; community tools can only be installed into LXC containers", guestID, vm.Type)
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

func formatOptionalGuest(guest *guestOutput) string {
	if guest == nil {
		return ""
	}
	return fmt.Sprintf("%d/%s/%s", guest.ID, guest.Name, guest.Type)
}

func redactCommunityScriptEnv(env []core.EnvOverride) []core.EnvOverride {
	return core.RedactEnvOverrides(env)
}

func formatCommunityScriptEnv(env []core.EnvOverride) string {
	if len(env) == 0 {
		return ""
	}

	parts := make([]string, 0, len(env))
	for _, override := range env {
		parts = append(parts, override.Name+"="+override.Value)
	}

	return strings.Join(parts, ", ")
}

func detectCreatedGuests(before, after []*api.VM, nodeName string) []guestOutput {
	beforeGuests := map[guestIdentity]struct{}{}
	for _, vm := range before {
		if vm != nil {
			beforeGuests[guestIdentityFromVM(vm)] = struct{}{}
		}
	}

	var created []guestOutput
	for _, vm := range after {
		if vm == nil || vm.Node != nodeName {
			continue
		}
		if _, existed := beforeGuests[guestIdentityFromVM(vm)]; existed {
			continue
		}
		created = append(created, vmToGuestOutput(vm))
	}

	return created
}

type guestIdentity struct {
	id            int
	node          string
	guestType     string
	sourceProfile string
}

func guestIdentityFromVM(vm *api.VM) guestIdentity {
	if vm == nil {
		return guestIdentity{}
	}

	return guestIdentity{
		id:            vm.ID,
		node:          vm.Node,
		guestType:     vm.Type,
		sourceProfile: vm.SourceProfile,
	}
}

func formatGuestOutputs(guests []guestOutput) string {
	if len(guests) == 0 {
		return ""
	}

	parts := make([]string, 0, len(guests))
	for _, guest := range guests {
		parts = append(parts, fmt.Sprintf("%d/%s/%s", guest.ID, guest.Name, guest.Type))
	}

	return strings.Join(parts, ", ")
}

func ensureCommunityScriptsEnabled(session *cliSession) error {
	if session == nil || session.cfg == nil {
		return fmt.Errorf("configuration unavailable")
	}
	if core.Enabled(session.cfg) {
		return nil
	}

	return fmt.Errorf("community-scripts plugin is not enabled; add %q to plugins.enabled", communityScriptsPluginID)
}

func communityScriptToOutput(script core.Script) communityScriptOutput {
	return core.DescribeScript(script)
}
