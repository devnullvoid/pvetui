package extensions

import (
	"encoding/json"
	"fmt"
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
	Aliases   []string  `json:"aliases,omitempty"`
	Flags     []CLIFlag `json:"flags,omitempty"`
	Name      string    `json:"name"`
	Summary   string    `json:"summary"`
	Arguments []string  `json:"arguments,omitempty"`
	Action    string    `json:"action"`
	Complete  bool      `json:"complete,omitempty"`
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
	Command  string              `json:"command"`
	Args     []string            `json:"args,omitempty"`
	Complete bool                `json:"complete,omitempty"`
	Flags    map[string][]string `json:"flags,omitempty"`
	Prefix   string              `json:"prefix,omitempty"`
}

// CLIResult supplies structured output, a table, or completion candidates.
type CLIResult struct {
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
		if err != nil || !action.StructuredResult || action.Scope != "global" || len(action.HostOperations) != 0 {
			return fmt.Errorf("CLI command %q requires a structured global action", command.Name)
		}
	}
	return nil
}
