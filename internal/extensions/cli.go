package extensions

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// CLIRegistration declares a command namespace and its runnable subcommands.
type CLIRegistration struct {
	Name     string       `json:"name"`
	Aliases  []string     `json:"aliases,omitempty"`
	Summary  string       `json:"summary"`
	Commands []CLICommand `json:"commands"`
}

// CLICommand binds a positional argument list to a structured action.
type CLICommand struct {
	TargetGuestType string    `json:"target_guest_type,omitempty"`
	Aliases         []string  `json:"aliases,omitempty"`
	Flags           []CLIFlag `json:"flags,omitempty"`
	Name            string    `json:"name"`
	Summary         string    `json:"summary"`
	Arguments       []string  `json:"arguments,omitempty"`
	Action          string    `json:"action"`
	Complete        bool      `json:"complete,omitempty"`
}

// CLIFlag declares a local flag and optional host target completion.
type CLIFlag struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Help       string `json:"help"`
	Completion string `json:"completion,omitempty"`
}

// CLIRequest identifies the subcommand and its argument or completion prefix.
type CLIRequest struct {
	Target   *CLITarget          `json:"target,omitempty"`
	Command  string              `json:"command"`
	Args     []string            `json:"args,omitempty"`
	Complete bool                `json:"complete,omitempty"`
	Flags    map[string][]string `json:"flags,omitempty"`
	Prefix   string              `json:"prefix,omitempty"`
}

// CLITarget describes the resolved endpoint without connection credentials.
type CLITarget struct {
	Node          string          `json:"node"`
	Host          string          `json:"host"`
	SSHUser       string          `json:"ssh_user"`
	GuestID       int             `json:"guest_id,omitempty"`
	GuestName     string          `json:"guest_name,omitempty"`
	GuestType     string          `json:"guest_type,omitempty"`
	Guest         json.RawMessage `json:"guest,omitempty"`
	Profile       string          `json:"profile"`
	LegacyProfile string          `json:"legacy_profile,omitempty"`
}

// CLIResult supplies structured output, a table, or completion candidates.
type CLIResult struct {
	Failure    string          `json:"failure,omitempty"`
	JSON       json.RawMessage `json:"json,omitempty"`
	Columns    []string        `json:"columns,omitempty"`
	Rows       [][]string      `json:"rows,omitempty"`
	Message    string          `json:"message,omitempty"`
	Candidates []string        `json:"candidates,omitempty"`
}

func (m Manifest) validateCLI() error {
	if m.CLI == nil {
		return nil
	}
	spec := m.CLI
	if !identifier.MatchString(spec.Name) || spec.Summary == "" || len(spec.Commands) == 0 {
		return fmt.Errorf("invalid CLI namespace")
	}
	seen := map[string]bool{spec.Name: true}
	for _, alias := range spec.Aliases {
		if !identifier.MatchString(alias) || seen[alias] {
			return fmt.Errorf("invalid CLI alias %q", alias)
		}
		seen[alias] = true
	}
	seen = make(map[string]bool)
	for _, command := range spec.Commands {
		if !identifier.MatchString(command.Name) || command.Name == "help" || seen[command.Name] || command.Summary == "" {
			return fmt.Errorf("invalid CLI subcommand %q", command.Name)
		}
		seen[command.Name] = true
		for _, alias := range command.Aliases {
			if !identifier.MatchString(alias) || alias == "help" || seen[alias] {
				return fmt.Errorf("invalid CLI subcommand alias %q", alias)
			}
			seen[alias] = true
		}
		if command.TargetGuestType != "" && command.TargetGuestType != "lxc" && command.TargetGuestType != "qemu" {
			return fmt.Errorf("invalid CLI target guest type")
		}
		flags := make(map[string]bool)
		for _, flag := range command.Flags {
			if !identifier.MatchString(flag.Name) || flag.Name == "help" || flags[flag.Name] ||
				(flag.Type != "string" && flag.Type != "strings" && flag.Type != "boolean") ||
				(flag.Completion != "" && (flag.Completion != "guest" || flag.Type != "string")) {
				return fmt.Errorf("invalid CLI flag %q", flag.Name)
			}
			flags[flag.Name] = true
		}
		for _, argument := range command.Arguments {
			if !identifier.MatchString(argument) {
				return fmt.Errorf("invalid CLI argument %q", argument)
			}
		}
		action, err := m.FindAction(command.Action)
		if err != nil || !action.StructuredResult || action.Scope != "global" {
			return fmt.Errorf("CLI command %q requires a structured global action", command.Name)
		}
		for _, operation := range action.HostOperations {
			if operation == CLISSHOperation {
				if command.TargetGuestType == "" {
					return fmt.Errorf("CLI command %q requires a target guest type for %s", command.Name, operation)
				}
				continue
			}
			if !isSharedHostServiceOperation(operation) {
				return fmt.Errorf("CLI command %q cannot request host operation %q", command.Name, operation)
			}
		}
	}
	return nil
}

// CLISSHOperation requests one streamed SSH command against the resolved CLI node.
const CLISSHOperation = "cli.ssh"

// CLISSHResult records the remote exit status and inventory delta.
type CLISSHResult struct {
	ExitCode      int             `json:"exit_code"`
	Failure       string          `json:"failure,omitempty"`
	CreatedGuests json.RawMessage `json:"created_guests,omitempty"`
	Warnings      []string        `json:"warnings,omitempty"`
}

// RunCLI executes a structured CLI action with its declared target operations.
func RunCLI(ctx context.Context, dir string, action Action, request CLIRequest, result *CLIResult, progress func(string), ssh func(context.Context, string, bool) (CLISSHResult, error)) error {
	called := false
	return run(ctx, dir, action, request, result, progress, func(ctx context.Context, event pluginEvent) (any, error) {
		if value, handled, err := runHostService(dir, action, event); handled {
			return value, err
		}
		if event.Operation != CLISSHOperation || !slices.Contains(action.HostOperations, CLISSHOperation) || ssh == nil || request.Complete {
			return nil, fmt.Errorf("CLI host operation unavailable")
		}
		if called {
			return nil, fmt.Errorf("CLI action may run only one SSH command")
		}
		called = true
		return ssh(ctx, event.Command, event.Unattended)
	})
}
