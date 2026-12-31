// Command pvetui-command-runner browses and runs approved diagnostic commands.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	commandrunner "github.com/devnullvoid/pvetui/cmd/pvetui-command-runner/internal/command-runner"
	"github.com/devnullvoid/pvetui/internal/extensions"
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
	case "save-command", "delete-command":
		dir := savedCommandDir(request.DataDir, input.Values["target"])
		command := input.Values["command"]
		if dir == "" || !validCustomCommand(command) {
			return failure(fmt.Errorf("invalid saved command or storage target"))
		}
		update := saveCommand
		if request.Action == "delete-command" {
			update = deleteSavedCommand
		}
		if err := update(dir, command); err != nil {
			return failure(err)
		}
		return encoder.Encode(map[string]any{"type": "result", "result": true})
	case "run-node", "run-guest":
		scope := "node"
		if request.Action == "run-guest" {
			scope = "guest"
		}
		target := scope
		title := input.Node
		if input.Guest != nil {
			target = input.Guest.Type
			title = fmt.Sprintf("guest %d (%s)", input.Guest.ID, input.Node)
		}
		storage := savedCommandDir(request.DataDir, target)
		call := func(action, command string) extensions.ActionCall {
			return extensions.ActionCall{Action: action, Values: map[string]string{"target": target, "command": command}}
		}
		command := input.Values["command"]
		interactive := command == ""
		var saved map[string]string
		if interactive {
			names, err := commandNames(input, scope)
			if err != nil {
				return failure(err)
			}
			input.Values = make(map[string]string)
			for command == "" {
				saved, err = loadSavedCommands(storage)
				if err != nil {
					return failure(err)
				}
				choices := slices.Concat([]string{customCommandChoice}, slices.Sorted(maps.Keys(saved)), names)
				descriptions := map[string]string{customCommandChoice: "Type and run a non-interactive command"}
				for _, name := range names {
					descriptions[name] = commandrunner.GetCommandDescription(name)
				}
				deletes := make(map[string]extensions.ActionCall, len(saved))
				for id, line := range saved {
					descriptions[id] = "Saved custom command"
					deletes[id] = call("delete-command", line)
				}
				fields := map[string]any{
					"title": "Approved command on " + title, "choices": choices, "descriptions": descriptions,
					"labels": saved, "delete_actions": deletes, "shortcuts": map[string]string{customCommandChoice: "!"},
				}
				if err := host("select-command", "ui.prompt", "command", fields, &command); err != nil {
					return failure(err)
				}
				if command == customCommandChoice {
					var custom string
					if err := host("enter-custom", "ui.prompt", "custom-command", map[string]any{"title": "Run custom command on " + title}, &custom); err != nil {
						return failure(err)
					}
					input.Values["custom-command"] = custom
					if custom == "" {
						command = ""
					}
				} else if _, exists := saved[command]; !exists && len(commandrunner.ParseTemplate(command).Parameters) > 0 {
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
		} else {
			var err error
			saved, err = loadSavedCommands(storage)
			if err != nil {
				return failure(err)
			}
		}
		prepared, _, err := selectedCommand(input, scope, saved)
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
		result := extensions.Table{Title: "Command Runner • Result", Columns: []string{"Stream", "Output"}, Rows: rows, RepeatOnClose: interactive, OutputView: true}
		if interactive && storage != "" && command == customCommandChoice &&
			slices.ContainsFunc(rows, func(row []string) bool { return slices.Equal(row, []string{"Exit code", "0"}) }) &&
			!slices.ContainsFunc(rows, func(row []string) bool { return len(row) > 0 && row[0] == "Error" }) {
			save := call("save-command", prepared)
			result.Save = &save
		}
		return encoder.Encode(result)
	default:
		return fmt.Errorf("unsupported command runner action")
	}
}
