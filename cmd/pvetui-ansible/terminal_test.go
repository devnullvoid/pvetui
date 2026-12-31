package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func TestAutomationTerminalMode(t *testing.T) {
	for _, tc := range []struct {
		mode string
		args []string
		want bool
		err  bool
	}{
		{mode: "auto"},
		{mode: "auto", args: []string{"-k"}, want: true},
		{mode: "auto", args: []string{"--vault-id", "example@prompt"}, want: true},
		{mode: "auto", args: []string{"--vault-id=example@file"}},
		{mode: "true", want: true},
		{mode: "false", args: []string{"--ask-become-pass"}, err: true},
	} {
		got, err := automationTerminal(tc.mode, tc.args)
		if got != tc.want || (err != nil) != tc.err {
			t.Errorf("automationTerminal(%q, %v) = %v, %v", tc.mode, tc.args, got, err)
		}
	}
}

func TestTerminalAutomationPassesStatusAndCleansInventory(t *testing.T) {
	var out bytes.Buffer
	reply := `{"type":"host_response","id":"terminal","result":{"exit_code":7}}`
	table, err := terminalAutomation(json.NewDecoder(strings.NewReader(reply)), json.NewEncoder(&out),
		runPlaybook, time.Minute, true,
		ansible.InventoryResult{Text: "all: {}", Format: ansible.InventoryFormatYAML},
		inventorySettings{}, ansible.AdhocOptions{}, ansible.PlaybookOptions{PlaybookPath: "example.yml", CheckMode: true})
	if err != nil || !table.CommandFailed || len(table.Rows) != 1 || table.Rows[0][0] != "Exit code: 7" {
		t.Fatalf("unexpected terminal result: %+v, %v", table, err)
	}
	var frame struct {
		Operation string                          `json:"operation"`
		Terminal  extensions.LocalTerminalRequest `json:"terminal"`
	}
	if err := json.NewDecoder(&out).Decode(&frame); err != nil {
		t.Fatal(err)
	}
	if frame.Operation != extensions.LocalTerminalOperation || frame.Terminal.Executable != "ansible-playbook" ||
		strings.Join(frame.Terminal.Args[2:], " ") != "example.yml --check" {
		t.Fatalf("unexpected terminal request: %+v", frame)
	}
	if _, err := os.Stat(frame.Terminal.Args[1]); !os.IsNotExist(err) {
		t.Fatalf("temporary inventory survived terminal response: %v", err)
	}
}
