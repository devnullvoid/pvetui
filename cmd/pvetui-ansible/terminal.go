package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func automationTerminal(mode string, args []string) (bool, error) {
	requiresTTY := false
	for i, arg := range args {
		switch arg {
		case "-k", "-K", "-J", "--ask-pass", "--ask-become-pass", "--ask-vault-pass":
			requiresTTY = true
		case "--vault-id":
			requiresTTY = i+1 < len(args) && strings.HasSuffix(args[i+1], "@prompt") || requiresTTY
		default:
			if strings.HasPrefix(arg, "--vault-id=") && strings.HasSuffix(arg, "@prompt") {
				requiresTTY = true
			}
		}
	}
	switch mode {
	case "", "auto":
		return requiresTTY, nil
	case "true":
		return true, nil
	case "false":
		if requiresTTY {
			return false, fmt.Errorf("password and vault prompts require a terminal")
		}
		return false, nil
	default:
		return false, fmt.Errorf("terminal mode must be auto, true, or false")
	}
}

func terminalAutomation(decoder *json.Decoder, encoder *json.Encoder, title string, timeout time.Duration, interactive bool,
	inventory ansible.InventoryResult, settings inventorySettings, adhoc ansible.AdhocOptions, playbook ansible.PlaybookOptions,
) (extensions.Table, error) {
	var (
		args    []string
		cleanup func()
		err     error
	)
	executable := "ansible"
	if playbook.PlaybookPath != "" {
		executable = "ansible-playbook"
		args, cleanup, err = ansible.PreparePlaybookInventory(inventory, playbook)
	} else {
		args, cleanup, err = ansible.PrepareAdhocInventory(inventory, adhoc)
	}
	if err != nil {
		return extensions.Table{}, err
	}
	defer cleanup()
	env := make(map[string]string, len(settings.Env)+len(inventory.Env))
	maps.Copy(env, settings.Env)
	maps.Copy(env, inventory.Env)
	request := extensions.LocalTerminalRequest{
		Executable: executable, Args: args, Env: env, TimeoutMS: max(1, timeout.Milliseconds()),
	}
	if err := encoder.Encode(map[string]any{
		"type": "host_request", "operation": extensions.LocalTerminalOperation, "id": "terminal", "terminal": request,
	}); err != nil {
		return extensions.Table{}, err
	}
	var status extensions.LocalTerminalResult
	if err := readToolkitResponse(decoder, "terminal", &status); err != nil {
		return extensions.Table{}, err
	}
	rows := [][]string{{fmt.Sprintf("Exit code: %d", status.ExitCode)}}
	if status.Failure != "" {
		rows = append(rows, []string{status.Failure})
	}
	return extensions.Table{
		Title: title + " · Terminal Result", Columns: []string{"Status"}, Rows: rows,
		OutputView: true, RepeatOnClose: interactive, CommandFailed: status.ExitCode != 0,
	}, nil
}
