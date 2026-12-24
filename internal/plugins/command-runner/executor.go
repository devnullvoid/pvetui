package commandrunner

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ExecutionResult represents the result of a command execution
type ExecutionResult struct {
	Command   string
	Output    string
	Error     error
	ExitCode  int
	Duration  time.Duration
	Truncated bool
}

// Executor handles command execution on various targets
type Executor struct {
	config    Config
	validator *Validator
	sshClient SSHClient
	apiClient ProxmoxAPIClient
}

// SSHClient interface for SSH command execution (abstraction for testing)
type SSHClient interface {
	ExecuteCommand(ctx context.Context, host, command string) (output string, err error)
	ExecuteContainerCommand(ctx context.Context, host string, containerID int, command string) (output string, err error)
}

// ProxmoxAPIClient interface for Proxmox API operations (abstraction for testing)
type ProxmoxAPIClient interface {
	ExecuteGuestAgentCommand(ctx context.Context, vm VM, command []string, timeout time.Duration) (stdout, stderr string, exitCode int, err error)
}

// VM represents a minimal VM structure needed for guest agent execution
type VM struct {
	ID           int
	Node         string
	Type         string
	Status       string
	AgentEnabled bool
	AgentRunning bool
	OSType       string
}

// NewExecutor creates a new command executor
func NewExecutor(config Config, sshClient SSHClient, apiClient ProxmoxAPIClient) *Executor {
	return &Executor{
		config:    config,
		validator: NewValidator(config),
		sshClient: sshClient,
		apiClient: apiClient,
	}
}

// ExecuteHostCommand executes a command on a Proxmox host via SSH
func (e *Executor) ExecuteHostCommand(ctx context.Context, host, command string) ExecutionResult {
	start := time.Now()

	result := ExecutionResult{
		Command: command,
	}

	// Validate command against whitelist
	if err := e.validator.ValidateCommand(TargetHost, command); err != nil {
		result.Error = err
		result.Duration = time.Since(start)
		return result
	}

	// Create context with timeout
	ctx, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()

	// Execute command via SSH
	output, err := e.sshClient.ExecuteCommand(ctx, host, command)
	result.Duration = time.Since(start)

	return e.finishExecution(result, output, err)
}

// ExecuteContainerCommand executes a command in an LXC container via SSH to the host.
// It uses 'pct exec' to run the command inside the container.
func (e *Executor) ExecuteContainerCommand(ctx context.Context, host string, containerID int, command string) ExecutionResult {
	start := time.Now()

	result := ExecutionResult{
		Command: command,
	}

	// Validate command against whitelist
	if err := e.validator.ValidateCommand(TargetContainer, command); err != nil {
		result.Error = err
		result.Duration = time.Since(start)
		return result
	}

	// Create context with timeout
	ctx, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()

	// Execute command via SSH + pct exec
	output, err := e.sshClient.ExecuteContainerCommand(ctx, host, containerID, command)
	result.Duration = time.Since(start)

	return e.finishExecution(result, output, err)
}

// ExecuteVMCommand executes a command in a QEMU VM via guest agent
func (e *Executor) ExecuteVMCommand(ctx context.Context, vm VM, command string) ExecutionResult {
	start := time.Now()

	result := ExecutionResult{
		Command: command,
	}

	// Validate command against whitelist using VM context
	if err := e.validator.ValidateVMCommand(vm, command); err != nil {
		result.Error = err
		result.Duration = time.Since(start)
		return result
	}

	// Check API client is available
	if e.apiClient == nil {
		result.Error = fmt.Errorf("API client not configured")
		result.Duration = time.Since(start)
		return result
	}

	// Create context with timeout
	ctx, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()

	// Split command into array for guest agent, respecting guest OS
	cmdParts := e.buildGuestAgentCommand(vm, command)

	// Execute command via guest agent
	stdout, stderr, exitCode, err := e.apiClient.ExecuteGuestAgentCommand(ctx, vm, cmdParts, e.config.Timeout)
	result.Duration = time.Since(start)
	result.ExitCode = exitCode

	// Combine stdout and stderr
	output := stdout
	if stderr != "" {
		output = stdout + "\n--- stderr ---\n" + stderr
	}

	return e.finishExecution(result, output, err)
}

// ExecuteCustomHostCommand executes an arbitrary command on a host via SSH without
// whitelist validation. The command must be non-interactive; sudo requiring a password
// will fail immediately because no PTY is allocated.
func (e *Executor) ExecuteCustomHostCommand(ctx context.Context, host, command string) ExecutionResult {
	start := time.Now()

	result := ExecutionResult{Command: command}

	ctx, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()

	output, err := e.sshClient.ExecuteCommand(ctx, host, command)
	result.Duration = time.Since(start)

	return e.finishExecution(result, output, err)
}

// ExecuteCustomContainerCommand executes an arbitrary command in an LXC container via
// SSH + pct exec without whitelist validation.
func (e *Executor) ExecuteCustomContainerCommand(ctx context.Context, host string, containerID int, command string) ExecutionResult {
	start := time.Now()

	result := ExecutionResult{Command: command}

	ctx, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()

	output, err := e.sshClient.ExecuteContainerCommand(ctx, host, containerID, "/bin/sh -c "+shellQuoteArg(command))
	result.Duration = time.Since(start)

	return e.finishExecution(result, output, err)
}

// ExecuteCustomVMCommand executes an arbitrary command in a QEMU VM via the guest
// agent without whitelist validation.
func (e *Executor) ExecuteCustomVMCommand(ctx context.Context, vm VM, command string) ExecutionResult {
	start := time.Now()

	result := ExecutionResult{Command: command}

	if e.apiClient == nil {
		result.Error = fmt.Errorf("API client not configured")
		result.Duration = time.Since(start)
		return result
	}

	ctx, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()

	cmdParts := e.buildGuestAgentCommand(vm, command)

	stdout, stderr, exitCode, err := e.apiClient.ExecuteGuestAgentCommand(ctx, vm, cmdParts, e.config.Timeout)
	result.Duration = time.Since(start)
	result.ExitCode = exitCode

	output := stdout
	if stderr != "" {
		output = stdout + "\n--- stderr ---\n" + stderr
	}

	return e.finishExecution(result, output, err)
}

func (e *Executor) finishExecution(result ExecutionResult, output string, err error) ExecutionResult {
	if err != nil {
		result.Error = fmt.Errorf("execution failed: %w", err)
		var exit interface{ ExitStatus() int }
		if errors.As(err, &exit) {
			result.ExitCode = exit.ExitStatus()
		} else if result.ExitCode == 0 {
			result.ExitCode = -1
		}
	}
	if len(output) > e.config.MaxOutputSize {
		result.Output = output[:e.config.MaxOutputSize]
		result.Truncated = true
	} else {
		result.Output = output
	}
	return result
}

func (e *Executor) buildGuestAgentCommand(vm VM, command string) []string {
	switch detectOSFamily(vm.OSType) {
	case OSFamilyWindows:
		return []string{
			"powershell.exe",
			"-NoProfile",
			"-NonInteractive",
			"-ExecutionPolicy", "Bypass",
			"-Command", command,
		}
	default:
		return []string{"/bin/sh", "-c", command}
	}
}
