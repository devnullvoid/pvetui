package main

import (
	"encoding/json"
	"fmt"
	"strings"

	cs "github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func executeInstallerCLI(decoder *json.Decoder, encoder *json.Encoder, target *extensions.CLITarget, script cs.ScriptOutput, env []cs.EnvOverride, command string, unattended bool) (extensions.CLIResult, error) {
	var result extensions.CLIResult
	message := fmt.Sprintf("Installing %s on %s (%s) as %s...", script.Slug, target.Node, target.Host, target.SSHUser)
	var guest string
	if target.GuestID != 0 {
		guest = fmt.Sprintf("%d/%s/%s", target.GuestID, target.GuestName, target.GuestType)
		message = fmt.Sprintf("Installing %s in LXC %d on node %s (%s) as %s...", script.Slug, target.GuestID, target.Node, target.Host, target.SSHUser)
	}
	if err := encoder.Encode(map[string]string{"type": "progress", "message": message}); err != nil {
		return result, err
	}
	if err := encoder.Encode(map[string]any{
		"type": "host_request", "id": "install", "operation": extensions.CLISSHOperation,
		"command": command, "unattended": unattended,
	}); err != nil {
		return result, err
	}
	var response struct {
		Type   string                   `json:"type"`
		ID     string                   `json:"id"`
		Error  string                   `json:"error"`
		Result *extensions.CLISSHResult `json:"result"`
	}
	if err := decoder.Decode(&response); err != nil {
		return result, err
	}
	if response.Type != "host_response" || response.ID != "install" {
		return result, fmt.Errorf("invalid SSH response")
	}
	if response.Error != "" {
		return result, fmt.Errorf("%s", response.Error)
	}
	if response.Result == nil {
		return result, fmt.Errorf("host returned no SSH result")
	}
	run := response.Result
	if run.Failure != "" {
		result.Failure = "community script install failed: " + run.Failure
	}
	var err error
	result.JSON, err = json.Marshal(struct {
		Node           string           `json:"node"`
		Host           string           `json:"host"`
		SSHUser        string           `json:"ssh_user"`
		ExitCode       int              `json:"exit_code"`
		NonInteractive bool             `json:"non_interactive"`
		Env            []cs.EnvOverride `json:"env,omitempty"`
		Script         cs.ScriptOutput  `json:"script"`
		Guest          json.RawMessage  `json:"guest,omitempty"`
		CreatedGuests  json.RawMessage  `json:"created_guests,omitempty"`
		Warnings       []string         `json:"warnings,omitempty"`
	}{target.Node, target.Host, target.SSHUser, run.ExitCode, unattended, env, script, target.Guest, run.CreatedGuests, run.Warnings})
	if err != nil {
		return result, err
	}
	var created []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if len(run.CreatedGuests) != 0 {
		if err := json.Unmarshal(run.CreatedGuests, &created); err != nil {
			return result, err
		}
	}
	var names, overrides []string
	for _, item := range created {
		names = append(names, fmt.Sprintf("%d/%s/%s", item.ID, item.Name, item.Type))
	}
	for _, item := range env {
		overrides = append(overrides, item.Name+"="+item.Value)
	}
	result.Columns = []string{"FIELD", "VALUE"}
	result.Rows = [][]string{
		{"Node", target.Node}, {"Host", target.Host}, {"SSH User", target.SSHUser},
		{"Script", script.Slug}, {"Guest", guest}, {"Non-interactive", fmt.Sprintf("%t", unattended)},
		{"Overrides", strings.Join(overrides, ", ")}, {"Created Guests", strings.Join(names, ", ")},
		{"Warnings", strings.Join(run.Warnings, "; ")}, {"Exit Code", fmt.Sprintf("%d", run.ExitCode)},
	}
	return result, nil
}
