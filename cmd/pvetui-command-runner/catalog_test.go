package main

import (
	"testing"

	"github.com/devnullvoid/pvetui/cmd/pvetui-command-runner/internal/wire"
)

func TestApprovedCommandValidatesTemplateBeforeExpansion(t *testing.T) {
	for _, tc := range []struct{ command, parameter, want string }{
		{"uptime", "", "uptime"},
		{"uptime", "extra", ""},
		{"uptime extra", "", ""},
		{"systemctl status {service}", "sshd.service", "systemctl status sshd.service"},
		{"systemctl status {service}", "--help", ""},
		{"systemctl status {service}", "two words", ""},
		{"systemctl status {service}", "a;b", ""},
	} {
		input := wire.Input{Node: "pve", Values: map[string]string{"command": tc.command, "parameter": tc.parameter}}
		got, err := approvedCommand(input, "node")
		if tc.want == "" {
			if err == nil {
				t.Errorf("accepted invalid command %q with parameter %q", tc.command, tc.parameter)
			}
		} else if err != nil || got != tc.want {
			t.Errorf("got %q, %v; want %q", got, err, tc.want)
		}
	}
}

func TestCustomCommandRequiresExplicitSelection(t *testing.T) {
	input := wire.Input{Node: "pve", Values: map[string]string{
		"command": "uptime", "custom-command": "printf '%s' test",
	}}
	if _, _, err := selectedCommand(input, "node", nil); err == nil {
		t.Fatal("accepted custom text without custom selection")
	}
	input.Values["command"] = "custom"
	if got, custom, err := selectedCommand(input, "node", nil); err != nil || !custom || got != input.Values["custom-command"] {
		t.Fatalf("custom selection = %q, %v, %v", got, custom, err)
	}
	input.Values["custom-command"] = " "
	if _, _, err := selectedCommand(input, "node", nil); err == nil {
		t.Fatal("accepted a blank custom command")
	}
}
