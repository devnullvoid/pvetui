package communityscripts

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// CanUpdateLXC checks the projected target type, state, and Community Scripts tag.
func CanUpdateLXC(id int, guestType, status, tags string, template bool) bool {
	if id <= 0 || guestType != "lxc" || status != "running" || template {
		return false
	}
	for _, tag := range strings.Split(tags, ";") {
		switch strings.TrimSpace(tag) {
		case "community-script", "community-scripts":
			return true
		}
	}
	return false
}

// UpdateLXC runs the container's own upstream updater in an interactive terminal.
func UpdateLXC(ctx context.Context, opts InstallOptions, vmid int) error {
	if opts.User == "" || opts.Host == "" || vmid <= 0 {
		return fmt.Errorf("update requires an SSH user, node address, and valid LXC ID")
	}
	opts.NonInteractive = false
	opts.Stdin, opts.Stdout, opts.Stderr = os.Stdin, os.Stdout, os.Stderr
	_, err := runLXCSSH(ctx, opts, lxcUpdateCommand(opts.User, vmid))
	return err
}

func lxcUpdateCommand(user string, vmid int) string {
	const updater = `if ! test -t 0 || ! test -t 1; then echo "Community Scripts update requires an interactive terminal" >&2; exit 1; fi; exec /usr/bin/update`
	command := fmt.Sprintf("pct exec %d --keep-env 0 -- /bin/sh -c %s", vmid, ShellQuote(updater))
	if !strings.EqualFold(user, "root") {
		return "sudo " + command
	}
	return command
}
