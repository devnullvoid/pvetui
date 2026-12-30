package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/internal/extensions"
	commandrunner "github.com/devnullvoid/pvetui/internal/plugins/command-runner"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func commandNames(input extensions.Input, scope string) ([]string, error) {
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

var safeCommandParameter = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@:-]{0,254}$`)

func approvedCommand(input extensions.Input, scope string) (string, error) {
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

func selectedCommand(input extensions.Input, scope string) (string, bool, error) {
	if command, ok := input.SavedCommands[input.Values["command"]]; ok {
		if input.Values["parameter"] != "" || input.Values["custom-command"] != "" {
			return "", false, fmt.Errorf("saved commands do not accept additional input")
		}
		return command, true, nil
	}
	if input.Values["command"] != extensions.CustomCommandChoice && input.Values["command"] != "custom" {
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
