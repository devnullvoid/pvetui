package extensions

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/ssh"
	"github.com/devnullvoid/pvetui/pkg/api"
)

// OpensTargetTerminal reports whether an action declares interactive target execution.
func (a Action) OpensTargetTerminal() bool {
	return slices.Contains(a.HostOperations, TargetTerminalOperation)
}

// RunTargetTerminal executes a command with the host's terminal and SSH settings.
func RunTargetTerminal(ctx context.Context, cfg *config.Config, input Input, address, command string, output io.Writer) error {
	if strings.TrimSpace(command) == "" || len(command) > 65536 || strings.ContainsAny(command, "\x00\r\n") {
		return fmt.Errorf("terminal execution requires a single nonempty command line of up to 65536 bytes")
	}
	settings := cfg.ResolveSSHSettings(input.SourceProfile)
	if settings.SSHUser == "" || address == "" || input.Node == "" {
		return fmt.Errorf("terminal execution requires a node address and SSH user")
	}
	guestID := 0
	if guest := input.Guest; guest != nil {
		if guest.Type != api.VMTypeLXC || guest.ID <= 0 || guest.Status != api.VMStatusRunning || guest.Template {
			return fmt.Errorf("terminal execution requires a running, non-template LXC")
		}
		guestID = guest.ID
	}
	return ssh.ExecuteTargetTerminal(ctx, ssh.NewDefaultExecutor(), settings.SSHUser, address, settings.SSHJumpHost, settings.SSHKeyfile, guestID, command, output)
}
