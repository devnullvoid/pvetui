package components

import (
	"context"
	"fmt"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/internal/ui/utils"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func (a *App) installExternalCommunityScript(ctx context.Context, input extensions.Input, address, reference string, defaults bool) error {
	script, err := communityscripts.ParseRepositoryScript(reference)
	if err != nil {
		return err
	}
	if input.Guest != nil && (input.Guest.ID <= 0 || input.Guest.Type != api.VMTypeLXC || input.Guest.Template || !script.SupportsGuestInstall()) {
		return fmt.Errorf("only addon scripts can run in an existing LXC")
	}

	ssh := a.Config().ResolveSSHSettings(input.SourceProfile)
	if ssh.SSHUser == "" || address == "" {
		return fmt.Errorf("configure the SSH user and node address before installing")
	}
	opts := communityscripts.InstallOptions{
		User: ssh.SSHUser, Host: address, Keyfile: ssh.SSHKeyfile, JumpHost: ssh.SSHJumpHost, Script: script,
	}
	if defaults {
		if input.Guest != nil || communityscripts.UnattendedPreset(script, false) != "generated" {
			return fmt.Errorf("profile defaults require a supported node installer")
		}
		env, err := a.communityScriptInstallDefaults(input.SourceProfile)
		if err != nil {
			return err
		}
		opts.Env = env
		opts.Preset = "default"
	}
	if err := communityscripts.VerifyScriptURL(script); err != nil {
		return err
	}

	return a.runCommunityScriptTerminal(ctx, func() error {
		fmt.Printf("\nInstalling %s on %s...\n", extensions.PlainText(reference), extensions.PlainText(input.Node))
		if input.Guest != nil {
			_, err := communityscripts.InstallScriptInLXCWithOptions(ctx, opts, input.Guest.ID)
			return err
		}
		_, err := communityscripts.InstallScriptWithOptions(ctx, opts)
		return err
	})
}

func (a *App) updateExternalCommunityScript(ctx context.Context, input extensions.Input, address string) error {
	guest := input.Guest
	if guest == nil || !communityscripts.CanUpdateLXC(guest.ID, guest.Type, guest.Status, guest.Tags, guest.Template) {
		return fmt.Errorf("updates require a running LXC tagged as a Community Scripts guest")
	}
	ssh := a.Config().ResolveSSHSettings(input.SourceProfile)
	if ssh.SSHUser == "" || address == "" {
		return fmt.Errorf("configure the SSH user and node address before updating")
	}
	opts := communityscripts.InstallOptions{User: ssh.SSHUser, Host: address, Keyfile: ssh.SSHKeyfile, JumpHost: ssh.SSHJumpHost}
	return a.runCommunityScriptTerminal(ctx, func() error {
		fmt.Printf("\nRunning the Community Scripts updater in LXC %d on %s...\n", guest.ID, extensions.PlainText(input.Node))
		err := communityscripts.UpdateLXC(ctx, opts, guest.ID)
		if ctx.Err() == nil {
			utils.WaitForEnterToReturn(err, "Update command finished. Review the output above for the result.", "Update command failed.")
		}
		return err
	})
}

func (a *App) runCommunityScriptTerminal(ctx context.Context, run func() error) error {
	var terminalErr error
	a.QueueUpdateDraw(func() {
		if terminalErr = ctx.Err(); terminalErr != nil {
			return
		}
		if !a.Suspend(func() { terminalErr = run() }) {
			terminalErr = fmt.Errorf("could not hand terminal control to SSH")
		}
	})
	a.Sync()
	return terminalErr
}

func (a *App) communityScriptInstallDefaults(profile string) ([]communityscripts.EnvOverride, error) {
	settings, err := communityscripts.LoadProfileDefaults(a.Config(), profile)
	if err != nil {
		return nil, err
	}
	env, configured, err := communityscripts.ProfileInstallEnv(settings, nil)
	if err != nil {
		return nil, err
	}
	if !configured {
		return nil, fmt.Errorf("no Community Scripts defaults are configured for this profile")
	}
	return env, nil
}

func (a *App) previewCommunityScriptDefaults(input *extensions.Input) {
	env, err := a.communityScriptInstallDefaults(input.SourceProfile)
	if err != nil {
		input.InstallDefaultsError = extensions.PlainText(err.Error())
		return
	}
	for _, item := range communityscripts.RedactEnvOverrides(env) {
		input.InstallDefaults = append(input.InstallDefaults, item.Name+"="+item.Value)
	}
}

func (a *App) externalCommunityScriptDefaults(profile, values string, save bool) (config.CommunityScriptDefaults, error) {
	if !save {
		return communityscripts.LoadProfileDefaults(a.Config(), profile)
	}
	defaults, err := communityscripts.ParseDefaultsForm(values)
	if err != nil {
		return defaults, err
	}
	return defaults, communityscripts.SaveProfileDefaults(profile, defaults)
}
