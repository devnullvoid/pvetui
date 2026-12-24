// Command pvetui-command-runner browses and runs approved diagnostic commands.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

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

	host := func(id, operation, field string, result any) error {
		request := map[string]any{"type": "host_request", "id": id, "operation": operation}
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
		command := input.Values["command"]
		interactive := command == ""
		for command == "" {
			if err := host("select-command", "ui.prompt", "command", &command); err != nil {
				return failure(err)
			}
			if command == extensions.CustomCommandChoice {
				var custom string
				if err := host("enter-custom", "ui.prompt", "custom-command", &custom); err != nil {
					return failure(err)
				}
				if custom == "" {
					command = ""
				}
			} else if len(commandrunner.ParseTemplate(command).Parameters) > 0 {
				var parameter string
				if err := host("enter-parameter", "ui.prompt", "parameter", &parameter); err != nil {
					return failure(err)
				}
				if parameter == "" {
					command = ""
				}
			}
		}
		if err := encoder.Encode(map[string]string{"type": "progress", "message": "Running command"}); err != nil {
			return err
		}
		var rows [][]string
		if err := host("command", "commands.run", "", &rows); err != nil {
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
