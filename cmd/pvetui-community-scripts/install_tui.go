package main

import (
	"fmt"

	cs "github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/wire"
)

func prepareTUIInstall(input wire.Input, reference string, env []cs.EnvOverride, preset string, verify func(cs.Script) error) (string, error) {
	script, err := cs.ParseRepositoryScript(reference)
	if err != nil {
		return "", err
	}
	if input.SSHUser == "" {
		return "", fmt.Errorf("configure the SSH user before installing")
	}
	if input.Guest != nil && !script.SupportsGuestInstall() {
		return "", fmt.Errorf("only addon scripts can run in an existing LXC")
	}
	if err := verify(script); err != nil {
		return "", err
	}
	if input.Guest == nil {
		return cs.BuildRemoteInstallCommandWithMode(input.SSHUser, script, env, preset, false)
	}
	command, err := cs.BuildInstallScriptCommandWithEnvAndPreset(cs.RawScriptURL(script), env, preset)
	if err != nil {
		return "", err
	}
	return "/bin/bash -lc " + cs.ShellQuote(command), nil
}
