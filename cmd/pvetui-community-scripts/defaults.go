package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func editDefaults(decoder *json.Decoder, encoder *json.Encoder, raw json.RawMessage) error {
	var input extensions.Input
	if err := json.Unmarshal(raw, &input); err != nil {
		return err
	}
	if len(input.Profiles) == 0 {
		return encoder.Encode(extensions.Table{
			Title: "Community Scripts Defaults", Columns: []string{"Status"},
			Rows: [][]string{{"Create a connection profile before setting defaults."}}, OutputView: true,
		})
	}
	for {
		if err := encoder.Encode(map[string]any{
			"type": "host_request", "id": "profile", "operation": "ui.prompt",
			"field": "profile", "choices": input.Profiles, "selected": input.SourceProfile, "filter": true,
		}); err != nil {
			return err
		}
		profile, err := readPromptReply(decoder, "profile")
		if err != nil {
			return err
		}
		if !slices.Contains(input.Profiles, profile) {
			return fmt.Errorf("unknown connection profile")
		}
		defaults, failure, err := requestDefaults(decoder, encoder, false)
		if err != nil {
			return err
		}
		if failure != "" {
			return encoder.Encode(map[string]string{"type": "error", "message": failure})
		}
		fields := defaultsFields(defaults)
		for {
			if err := encoder.Encode(map[string]any{
				"type": "host_request", "id": "settings", "operation": "ui.prompt",
				"field": "settings", "title": "Community Scripts Defaults · " + profile, "form": fields, "allow_back": true,
			}); err != nil {
				return err
			}
			values, err := readPromptReply(decoder, "settings")
			if err != nil {
				return err
			}
			if values == "" {
				break
			}
			_, failure, err := requestDefaults(decoder, encoder, true)
			if err != nil {
				return err
			}
			if failure == "" {
				return encoder.Encode(extensions.Table{
					Title: "Community Scripts Defaults", Columns: []string{"Profile", "Status"},
					Rows: [][]string{{profile, "Defaults saved."}}, OutputView: true,
				})
			}
			if _, err := prompt(decoder, encoder, "settings", nil, true, false, failure); err != nil {
				return err
			}
			var edits map[string]string
			if err := json.Unmarshal([]byte(values), &edits); err != nil {
				return err
			}
			for i := range fields {
				fields[i].Value = edits[fields[i].ID]
			}
		}
	}
}

func requestDefaults(decoder *json.Decoder, encoder *json.Encoder, save bool) (config.CommunityScriptDefaults, string, error) {
	var reply struct {
		Type   string                          `json:"type"`
		ID     string                          `json:"id"`
		Error  string                          `json:"error"`
		Result *config.CommunityScriptDefaults `json:"result"`
	}
	if err := encoder.Encode(map[string]any{
		"type": "host_request", "id": "defaults", "operation": extensions.CommunityScriptDefaultsOperation, "save": save,
	}); err != nil {
		return config.CommunityScriptDefaults{}, "", err
	}
	if err := decoder.Decode(&reply); err != nil {
		return config.CommunityScriptDefaults{}, "", err
	}
	if reply.Type != "host_response" || reply.ID != "defaults" || (reply.Error == "" && reply.Result == nil) {
		return config.CommunityScriptDefaults{}, "", fmt.Errorf("unexpected defaults response")
	}
	if reply.Error != "" {
		return config.CommunityScriptDefaults{}, reply.Error, nil
	}
	return *reply.Result, "", nil
}

func defaultsFields(defaults config.CommunityScriptDefaults) []extensions.FormField {
	vlan := ""
	if defaults.VLAN != 0 {
		vlan = strconv.Itoa(defaults.VLAN)
	}
	ssh := "Upstream default"
	if defaults.SSH != nil {
		ssh = "Disabled"
		if *defaults.SSH {
			ssh = "Enabled"
		}
	}
	return []extensions.FormField{
		{ID: "vlan", Label: "VLAN Tag", Value: vlan},
		{ID: "bridge", Label: "Bridge", Value: defaults.Bridge},
		modeField("ipv4", "IPv4 Mode", defaults.IPv4, "dhcp"),
		modeField("ipv6", "IPv6 Mode", defaults.IPv6, "auto", "dhcp", "none"),
		{ID: "dns", Label: "DNS Servers", Value: defaults.DNSServers},
		{ID: "domain", Label: "DNS Search Domain", Value: defaults.SearchDomain},
		{ID: "ssh", Label: "Guest Root SSH", Value: ssh, Choices: []string{"Upstream default", "Enabled", "Disabled"}},
		{ID: "keyfile", Label: "SSH Public Key File", Value: defaults.SSHPublicKeyFile},
		{ID: "template", Label: "Template Storage", Value: defaults.TemplateStorage},
		{ID: "storage", Label: "Container Storage", Value: defaults.ContainerStorage},
	}
}

func modeField(id, label, value string, options ...string) extensions.FormField {
	choices := append([]string{"Upstream default"}, options...)
	if value == "" {
		value = choices[0]
	}
	if !slices.Contains(choices, value) {
		choices = append(choices, value)
	}
	return extensions.FormField{ID: id, Label: label, Value: value, Choices: choices}
}
