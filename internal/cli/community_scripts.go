package cli

import (
	"fmt"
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

	ctx := cmd.Context()
	node, guest, guestOut, err := resolvePluginNodeOrGuest(ctx, session, nodeName, guestTarget, api.VMTypeLXC)
	if err != nil {
		return printError(err)
	}
	env, preset, err := communityScriptInstallSettings(cmd, session.cfg, node.SourceProfile, script, guestTarget)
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

	installOptions := core.InstallOptions{
		User: sshUser, Host: host, Keyfile: sshKeyfile, JumpHost: jumpHost,
		Script: script, Env: env, NonInteractive: nonInteractive, Preset: preset,
	}
	guestID := 0
	if guest != nil {
		guestID = guest.ID
	}
	exitCode, err := executePluginInstaller(ctx, installOptions, guestID)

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

func communityScriptNonInteractive(cmd *cobra.Command) bool {
	yes, _ := cmd.Flags().GetBool("yes")
	nonInteractive, _ := cmd.Flags().GetBool("non-interactive")

	return yes || nonInteractive
}

func communityScriptInstallSettings(cmd *cobra.Command, cfg *config.Config, source string, script core.Script, guestTarget string) ([]core.EnvOverride, string, error) {
	if source == "" {
		source = cfg.ActiveProfile
	}
	hostDefaults, _ := cmd.Flags().GetBool("host-defaults")
	ignore, _ := cmd.Flags().GetBool("ignore-profile-defaults")
	raw, _ := cmd.Flags().GetStringArray("set")
	return pluginInstallSettings(cmd.Context(), core.InstallerSettingsRequest{
		Script: script, Guest: guestTarget != "", NonInteractive: communityScriptNonInteractive(cmd),
		HostDefaults: hostDefaults, IgnoreDefaults: ignore, Overrides: raw, Profile: source,
		Legacy: cfg.ResolveCommunityScriptDefaults(source),
	})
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
