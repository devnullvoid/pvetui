package extensions

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/config"
	commandrunner "github.com/devnullvoid/pvetui/internal/plugins/command-runner"
	"github.com/devnullvoid/pvetui/pkg/api"
)

const targetExecOperation = "target.exec"

// NeedsTargetExecution reports whether the action needs a resolved host connection.
func (a Action) NeedsTargetExecution() bool {
	return slices.Contains(a.HostOperations, targetExecOperation) || a.OpensTargetTerminal()
}

// CustomCommandChoice is the host-provided picker entry for user-supplied commands.
const CustomCommandChoice = "Custom Command…"

// CommandHost carries the host connections for an already resolved target.
type CommandHost struct {
	Client   *api.Client
	Config   *config.Config
	Address  string
	Terminal func(context.Context, string) error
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
	cfg := commandrunner.DefaultConfig()
	ssh := commandrunner.NewSSHClient(commandrunner.SSHClientConfig{
		Username: user, KeyPath: settings.SSHKeyfile, Port: 22, Timeout: cfg.Timeout,
		JumpHost: commandrunner.JumpHostConfig{Addr: jump.Addr, User: jump.User, KeyPath: jump.Keyfile, Port: jump.Port},
	})
	executor := commandrunner.NewExecutor(cfg, ssh, commandrunner.NewAPIClientAdapter(host.Client))

	address := host.Address
	if address == "" {
		address = input.Node
	}
	var result commandrunner.ExecutionResult
	switch {
	case scope == "node":
		result = executor.ExecuteCustomHostCommand(ctx, address, command)
	case input.Guest.ID <= 0 || input.Guest.Status != api.VMStatusRunning:
		return nil, fmt.Errorf("command requires a running guest")
	case input.Guest.Type == api.VMTypeLXC:
		result = executor.ExecuteCustomContainerCommand(ctx, address, input.Guest.ID, command)
	case input.Guest.Type == api.VMTypeQemu:
		guest := input.Guest
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		agentStatus := host.Client.GuestAgentStatus(probeCtx, input.Node, guest.ID, true)
		cancel()
		if agentStatus != "running" {
			return nil, fmt.Errorf("QEMU guest agent did not respond")
		}
		vm := commandrunner.VM{ID: guest.ID, Node: input.Node, Type: guest.Type, Status: guest.Status, OSType: guest.OSType, AgentEnabled: true, AgentRunning: true}
		result = executor.ExecuteCustomVMCommand(ctx, vm, command)
	default:
		return nil, fmt.Errorf("unsupported guest type")
	}
	rows := [][]string{{"Command", command}, {"Duration", result.Duration.Round(time.Millisecond).String()}, {"Exit code", strconv.Itoa(result.ExitCode)}}
	if result.Error != nil {
		rows = append(rows, []string{"Error", result.Error.Error()})
	}
	for line := range strings.SplitSeq(strings.TrimRight(result.Output, "\r\n"), "\n") {
		if len(rows) >= 9999 {
			result.Truncated = true
			break
		}
		rows = append(rows, []string{"Output", line})
	}
	if result.Truncated {
		rows = append(rows, []string{"Output", "Output truncated"})
	}
	return rows, nil
}
