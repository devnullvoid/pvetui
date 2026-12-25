package components

import (
	"context"
	"fmt"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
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
		settings, err := communityscripts.LoadProfileDefaults(a.Config(), input.SourceProfile)
		if err != nil {
			return err
		}
		env, configured, err := communityscripts.ProfileInstallEnv(settings, nil)
		if err != nil {
			return err
		}
		if !configured {
			return fmt.Errorf("no Community Scripts defaults are configured for this profile")
		}
		opts.Env = env
		opts.Preset = "default"
	}
	if err := communityscripts.VerifyScriptURL(script); err != nil {
		return err
	}

	var installErr error
	a.QueueUpdateDraw(func() {
		if installErr = ctx.Err(); installErr != nil {
			return
		}
		if !a.Suspend(func() {
			fmt.Printf("\nInstalling %s on %s...\n", extensions.PlainText(reference), extensions.PlainText(input.Node))
			if input.Guest != nil {
				_, installErr = communityscripts.InstallScriptInLXCWithOptions(ctx, opts, input.Guest.ID)
			} else {
				_, installErr = communityscripts.InstallScriptWithOptions(ctx, opts)
			}
		}) {
			installErr = fmt.Errorf("could not hand terminal control to SSH")
			return
		}
	})
	a.Sync()
	return installErr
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
