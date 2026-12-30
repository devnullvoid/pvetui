package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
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
		defaults, err := loadDefaults(input, profile)
		if err != nil {
			return encoder.Encode(map[string]string{"type": "error", "message": err.Error()})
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
			next, err := communityscripts.ParseDefaultsForm(values)
			if err == nil {
				err = communityscripts.SaveProfileDefaultsAt(input.ConfigDir, profile, next)
			}
			if err == nil {
				return encoder.Encode(extensions.Table{
					Title: "Community Scripts Defaults", Columns: []string{"Profile", "Status"},
					Rows: [][]string{{profile, "Defaults saved."}}, OutputView: true,
				})
			}
			if _, err := prompt(decoder, encoder, "settings", nil, true, false, err.Error()); err != nil {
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

func loadDefaults(input extensions.Input, profile string) (config.CommunityScriptDefaults, error) {
	var legacy config.CommunityScriptDefaults
	if !filepath.IsAbs(input.ConfigDir) {
		return legacy, fmt.Errorf("profile defaults require a host configuration directory")
	}
	if raw := input.LegacyProfiles[profile]; len(raw) != 0 {
		if err := json.Unmarshal(raw, &legacy); err != nil {
			return legacy, err
		}
	}
	return communityscripts.LoadProfileDefaultsAt(input.ConfigDir, profile, legacy)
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
