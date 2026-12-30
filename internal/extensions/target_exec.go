package extensions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/ssh"
	"github.com/devnullvoid/pvetui/pkg/api"
)

const targetExecOperation = "target.exec"

// NeedsTargetExecution reports whether the action needs a resolved host connection.
func (a Action) NeedsTargetExecution() bool {
	return slices.Contains(a.HostOperations, targetExecOperation) || a.OpensTargetTerminal()
}

// CommandHost carries the host connections for an already resolved target.
type CommandHost struct {
	Client        *api.Client
	ProfileClient func(string) (*api.Client, error)
	Config        *config.Config
	Address       string
	Terminal      func(context.Context, string) error
	LocalTerminal func(context.Context, LocalTerminalRequest) (LocalTerminalResult, error)
}

func runTargetCommand(ctx context.Context, input Input, scope string, host CommandHost, command string) ([][]string, error) {
	if strings.TrimSpace(command) == "" || len(command) > 4096 || strings.ContainsAny(command, "\x00\r\n") {
		return nil, fmt.Errorf("execution requires a single nonempty command line of up to 4096 bytes")
	}
	if scope != "node" && (scope != "guest" || input.Guest == nil || input.Guest.Template) {
		return nil, fmt.Errorf("execution requires a resolved node or non-template guest")
	}
	if input.Node == "" || host.Client == nil || host.Config == nil {
		return nil, fmt.Errorf("command host connection unavailable")
	}
	settings := host.Config.ResolveSSHSettings(input.SourceProfile)
	user := settings.SSHUser
	if user == "" {
		user = host.Config.GetUser()
	}
	jump := settings.SSHJumpHost
	client := ssh.NewCommandClient(ssh.SSHClientConfig{
		Username: user, KeyPath: settings.SSHKeyfile, Port: 22, Timeout: api.DefaultAPITimeout,
		JumpHost: ssh.JumpHostConfig{Addr: jump.Addr, User: jump.User, KeyPath: jump.Keyfile, Port: jump.Port},
	})

	address := host.Address
	if address == "" {
		address = input.Node
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, api.DefaultAPITimeout)
	defer cancel()
	var output string
	var code int
	var runErr error
	switch {
	case scope == "node":
		output, runErr = client.ExecuteCommand(ctx, address, command)
	case input.Guest.ID <= 0 || input.Guest.Status != api.VMStatusRunning:
		return nil, fmt.Errorf("command requires a running guest")
	case input.Guest.Type == api.VMTypeLXC:
		output, runErr = client.ExecuteContainerCommand(ctx, address, input.Guest.ID, "/bin/sh -c "+ssh.QuoteArg(command))
	case input.Guest.Type == api.VMTypeQemu:
		guest := input.Guest
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		agentStatus := host.Client.GuestAgentStatus(probeCtx, input.Node, guest.ID, true)
		cancel()
		if agentStatus != "running" {
			return nil, fmt.Errorf("QEMU guest agent did not respond")
		}
		vm := &api.VM{ID: guest.ID, Node: input.Node, Type: guest.Type, Status: guest.Status, AgentEnabled: true, AgentRunning: true}
		var stderr string
		output, stderr, code, runErr = host.Client.ExecuteGuestAgentCommand(ctx, vm, api.GuestShellCommand(guest.OSType, command), api.DefaultAPITimeout)
		if stderr != "" {
			output += "\n--- stderr ---\n" + stderr
		}
	default:
		return nil, fmt.Errorf("unsupported guest type")
	}
	if runErr != nil {
		var exit interface{ ExitStatus() int }
		if errors.As(runErr, &exit) {
			code = exit.ExitStatus()
		} else if code == 0 {
			code = -1
		}
	}
	rows := [][]string{{"Command", command}, {"Duration", time.Since(start).Round(time.Millisecond).String()}, {"Exit code", strconv.Itoa(code)}}
	if runErr != nil {
		rows = append(rows, []string{"Error", fmt.Errorf("execution failed: %w", runErr).Error()})
	}
	const maxOutput = 1 << 20
	truncated := len(output) > maxOutput
	if truncated {
		output = output[:maxOutput]
	}
	for line := range strings.SplitSeq(strings.TrimRight(output, "\r\n"), "\n") {
		if len(rows) >= 9999 {
			truncated = true
			break
		}
		rows = append(rows, []string{"Output", line})
	}
	if truncated {
		rows = append(rows, []string{"Output", "Output truncated"})
	}
	return rows, nil
}
