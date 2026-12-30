// Command pvetui-command-runner browses and runs approved diagnostic commands.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/devnullvoid/pvetui/internal/extensions"
	commandrunner "github.com/devnullvoid/pvetui/internal/plugins/command-runner"
)

func main() {
	if err := report(os.Stdin, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func report(in io.Reader, out io.Writer) error {
	decoder := json.NewDecoder(in)
	encoder := json.NewEncoder(out)
	var request extensions.Request
	if err := decoder.Decode(&request); err != nil {
		return fmt.Errorf("decode plugin request: %w", err)
	}
	if request.ProtocolVersion != 1 {
		return fmt.Errorf("unsupported command runner request")
	}
	var input extensions.Input
	if err := json.Unmarshal(request.Input, &input); err != nil {
		return fmt.Errorf("decode command runner input: %w", err)
	}

	host := func(id, operation, field string, fields map[string]any, result any) error {
		request := map[string]any{"type": "host_request", "id": id, "operation": operation}
		maps.Copy(request, fields)
		if field != "" {
			request["field"] = field
			if field == "parameter" || field == "custom-command" {
				request["allow_back"] = true
			}
		}
		if err := encoder.Encode(request); err != nil {
			return err
		}
		var reply struct {
			Type   string          `json:"type"`
			ID     string          `json:"id"`
			Error  string          `json:"error"`
			Result json.RawMessage `json:"result"`
		}
		if err := decoder.Decode(&reply); err != nil {
			return fmt.Errorf("decode host response: %w", err)
		}
		if reply.Type != "host_response" || reply.ID != id {
			return fmt.Errorf("unexpected host response")
		}
		if reply.Error != "" {
			return fmt.Errorf("%s", reply.Error)
		}
		return json.Unmarshal(reply.Result, result)
	}
	failure := func(err error) error {
		return encoder.Encode(map[string]string{"type": "error", "message": err.Error()})
	}

	switch request.Action {
	case "run-node", "run-guest":
		scope := "node"
		if request.Action == "run-guest" {
			scope = "guest"
		}
		command := input.Values["command"]
		interactive := command == ""
		if interactive {
			names, err := commandNames(input, scope)
			if err != nil {
				return failure(err)
			}
			choices := slices.Concat([]string{extensions.CustomCommandChoice}, slices.Sorted(maps.Keys(input.SavedCommands)), names)
			descriptions := map[string]string{extensions.CustomCommandChoice: "Type and run a non-interactive command"}
			for _, name := range names {
				descriptions[name] = commandrunner.GetCommandDescription(name)
			}
			for id := range input.SavedCommands {
				descriptions[id] = "Saved custom command"
			}
			input.Values = make(map[string]string)
			for command == "" {
				if err := host("select-command", "ui.prompt", "command", map[string]any{"choices": choices, "descriptions": descriptions}, &command); err != nil {
					return failure(err)
				}
				if command == extensions.CustomCommandChoice {
					var custom string
					if err := host("enter-custom", "ui.prompt", "custom-command", nil, &custom); err != nil {
						return failure(err)
					}
					input.Values["custom-command"] = custom
					if custom == "" {
						command = ""
					}
				} else if _, saved := input.SavedCommands[command]; !saved && len(commandrunner.ParseTemplate(command).Parameters) > 0 {
					var parameter string
					if err := host("enter-parameter", "ui.prompt", "parameter", nil, &parameter); err != nil {
						return failure(err)
					}
					input.Values["parameter"] = parameter
					if parameter == "" {
						command = ""
					}
				}
			}
			input.Values["command"] = command
		}
		prepared, _, err := selectedCommand(input, scope)
		if err != nil {
			return failure(err)
		}
		if err := encoder.Encode(map[string]string{"type": "progress", "message": "Running command"}); err != nil {
			return err
		}
		var rows [][]string
		if err := host("command", "target.exec", "", map[string]any{"command": prepared}, &rows); err != nil {
			if !interactive {
				return failure(err)
			}
			return encoder.Encode(extensions.Table{Title: "Command Runner • Error", Columns: []string{"Message"}, Rows: [][]string{{err.Error()}}, RepeatOnClose: true, OutputView: true})
		}
		return encoder.Encode(extensions.Table{Title: "Command Runner • Result", Columns: []string{"Stream", "Output"}, Rows: rows, RepeatOnClose: interactive, OutputView: true})
	default:
		return fmt.Errorf("unsupported command runner action")
	}
}
