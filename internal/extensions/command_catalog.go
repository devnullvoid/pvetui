package extensions

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/config"
	commandrunner "github.com/devnullvoid/pvetui/internal/plugins/command-runner"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func commandNames(input Input, scope string) ([]string, error) {
	validator := commandrunner.NewValidator(commandrunner.DefaultConfig())
	var names []string
	switch scope {
	case "node":
		if input.Node == "" {
			return nil, fmt.Errorf("command catalog requires a resolved node")
		}
		names = validator.GetAllowedCommands(commandrunner.TargetHost)
	case "guest":
		if input.Guest == nil || input.Guest.Template {
			return nil, fmt.Errorf("command catalog requires a non-template guest")
		}
		switch input.Guest.Type {
		case api.VMTypeLXC:
			names = validator.GetAllowedCommands(commandrunner.TargetContainer)
		case api.VMTypeQemu:
			names = validator.GetAllowedVMCommands(commandrunner.VM{OSType: input.Guest.OSType})
		}
	default:
		return nil, fmt.Errorf("command catalog requires a node or guest target")
	}

	return names, nil
}

// CommandOptions lists the approved templates for the current target.
func CommandOptions(input Input, scope string) []string {
	names, _ := commandNames(input, scope)
	return names
}

func describeCommandOptions(choices []PromptChoice) {
	for i := range choices {
		switch {
		case choices[i].Value == CustomCommandChoice:
			choices[i].Description = "Type and run a non-interactive command"
		case choices[i].Label != "":
			choices[i].Description = "Saved custom command"
		default:
			choices[i].Description = commandrunner.GetCommandDescription(choices[i].Value)
		}
	}
}

const commandRunOperation = "commands.run"
const targetExecOperation = "target.exec"

// NeedsTargetExecution reports whether the action needs a resolved host connection.
func (a Action) NeedsTargetExecution() bool {
	return a.RunsCommand() || slices.Contains(a.HostOperations, targetExecOperation) || a.OpensTargetTerminal()
}

// CustomCommandChoice is the host-provided picker entry for user-supplied commands.
const CustomCommandChoice = "Custom Command…"

// RunsCommand reports whether the action requests host-mediated command execution.
func (a Action) RunsCommand() bool {
	return slices.Contains(a.HostOperations, commandRunOperation)
}

// CommandHost carries the host connections for an already resolved target.
type CommandHost struct {
	Client                  *api.Client
	Config                  *config.Config
	Address                 string
	CommunityScriptDefaults func(string, string, bool) (config.CommunityScriptDefaults, error)
	Terminal                func(context.Context, string) error
	InstallCommunityScript  func(context.Context, string, bool) error
}

var safeCommandParameter = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@:-]{0,254}$`)

func approvedCommand(input Input, scope string) (string, error) {
	names, err := commandNames(input, scope)
	if err != nil {
		return "", err
	}
	name := input.Values["command"]
	if !slices.Contains(names, name) {
		return "", fmt.Errorf("select a command from the approved target catalog")
	}
	template := commandrunner.ParseTemplate(name)
	value := input.Values["parameter"]
	if len(template.Parameters) == 0 {
		if value != "" {
			return "", fmt.Errorf("selected command does not accept a parameter")
		}
		return name, nil
	}
	if len(template.Parameters) != 1 || !safeCommandParameter.MatchString(value) {
		return "", fmt.Errorf("enter one name for the %s parameter", template.Parameters[0])
	}
	return template.FillTemplate(map[string]string{template.Parameters[0]: value})
}

func selectedCommand(input Input, scope string) (string, bool, error) {
	if command, ok := input.savedCommands[input.Values["command"]]; ok {
		if input.Values["parameter"] != "" || input.Values["custom-command"] != "" {
			return "", false, fmt.Errorf("saved commands do not accept additional input")
		}
		return command, true, nil
	}
	if input.Values["command"] != CustomCommandChoice && input.Values["command"] != "custom" {
		if input.Values["custom-command"] != "" {
			return "", false, fmt.Errorf("select Custom Command before supplying custom text")
		}
		command, err := approvedCommand(input, scope)
		return command, false, err
	}
	if names, err := commandNames(input, scope); err != nil || len(names) == 0 {
		return "", false, fmt.Errorf("custom command requires a supported target")
	}
	command := input.Values["custom-command"]
	if strings.TrimSpace(command) == "" || strings.ContainsAny(command, "\x00\r\n") || input.Values["parameter"] != "" {
		return "", false, fmt.Errorf("custom command requires one nonempty command line and no template parameter")
	}
	return command, true, nil
}

func runSelectedCommand(ctx context.Context, input Input, scope string, host CommandHost) ([][]string, error) {
	command, custom, err := selectedCommand(input, scope)
	if err != nil {
		return nil, err
	}
	return runTargetCommand(ctx, input, scope, host, command, custom)
}

func runTargetCommand(ctx context.Context, input Input, scope string, host CommandHost, command string, custom bool) ([][]string, error) {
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
		if custom {
			result = executor.ExecuteCustomHostCommand(ctx, address, command)
		} else {
			result = executor.ExecuteHostCommand(ctx, address, command)
		}
	case input.Guest.ID <= 0 || input.Guest.Status != api.VMStatusRunning:
		return nil, fmt.Errorf("command requires a running guest")
	case input.Guest.Type == api.VMTypeLXC:
		if custom {
			result = executor.ExecuteCustomContainerCommand(ctx, address, input.Guest.ID, command)
		} else {
			result = executor.ExecuteContainerCommand(ctx, address, input.Guest.ID, command)
		}
	case input.Guest.Type == api.VMTypeQemu:
		guest := input.Guest
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		agentStatus := host.Client.GuestAgentStatus(probeCtx, input.Node, guest.ID, true)
		cancel()
		if agentStatus != "running" {
			return nil, fmt.Errorf("QEMU guest agent did not respond")
		}
		vm := commandrunner.VM{ID: guest.ID, Node: input.Node, Type: guest.Type, Status: guest.Status, OSType: guest.OSType, AgentEnabled: true, AgentRunning: true}
		if custom {
			result = executor.ExecuteCustomVMCommand(ctx, vm, command)
		} else {
			result = executor.ExecuteVMCommand(ctx, vm, command)
		}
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
