package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/ansible"
	"gopkg.in/yaml.v3"
)

func readInventorySettings(dir, legacy string) (inventorySettings, error) {
	settings := inventorySettings{
		InventoryFormat: ansible.InventoryFormatYAML,
		Bootstrap: config.AnsibleBootstrapConfig{
			Username: "ansible", Shell: "/bin/bash", SudoersFileMode: "0440", Parallelism: 10, Timeout: "2m",
			CreateHome: true, ExcludeWindowsGuests: true, InstallAuthorizedKey: true, DryRunDefault: true,
		},
	}
	if !filepath.IsAbs(dir) {
		return settings, fmt.Errorf("plugin data directory must be absolute")
	}
	combined := make(map[string]any)
	if err := yaml.Unmarshal([]byte(legacy), &combined); err != nil {
		return settings, fmt.Errorf("invalid migrated toolkit settings")
	}
	owned, err := readSettingsMap(filepath.Join(dir, "settings.yml"))
	if err != nil {
		return settings, err
	}
	if combined == nil {
		combined = make(map[string]any)
	}
	maps.Copy(combined, owned)
	data, err := yaml.Marshal(combined)
	if err != nil {
		return settings, fmt.Errorf("encode toolkit settings: %w", err)
	}
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return settings, fmt.Errorf("invalid toolkit settings")
	}
	return settings, nil
}

func readSettingsMap(path string) (map[string]any, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- Fixed settings path in the plugin data directory.
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read toolkit settings: %w", err)
	}
	var settings map[string]any
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return nil, fmt.Errorf("invalid toolkit settings")
	}
	if settings == nil {
		settings = make(map[string]any)
	}
	return settings, nil
}

func editSettings(decoder *json.Decoder, encoder *json.Encoder, dataDir string, settings inventorySettings) (bool, error) {
	limitMode := strings.ToLower(strings.TrimSpace(settings.DefaultLimitMode))
	limits := []string{"selection", "all", "none"}
	if !slices.Contains(limits, limitMode) {
		limitMode = "selection"
	}
	fields := []extensions.FormField{
		{ID: "source", Label: "Inventory Source", Value: ansible.NormalizeInventorySource(settings.InventorySource),
			Choices: []string{ansible.InventorySourcePvetui, ansible.InventorySourceProxmox}},
		{ID: "format", Label: "Inventory Format", Value: ansible.NormalizeInventoryFormat(settings.InventoryFormat),
			Choices: []string{ansible.InventoryFormatYAML, ansible.InventoryFormatINI}},
		{ID: "style", Label: "Inventory Style", Value: ansible.NormalizeInventoryStyle(settings.InventoryStyle),
			Choices: []string{ansible.InventoryStyleCompact, ansible.InventoryStyleExpanded}},
		{ID: "user", Label: "Default SSH User", Value: settings.DefaultUser},
		{ID: "key", Label: "SSH Private Key", Value: settings.SSHPrivateKeyFile},
		{ID: "limit", Label: "Default Limit", Value: limitMode, Choices: limits},
		{ID: "ask-pass", Label: "Ask SSH Password", Value: strconv.FormatBool(settings.AskPass), Choices: []string{"false", "true"}},
		{ID: "ask-become-pass", Label: "Ask Become Password", Value: strconv.FormatBool(settings.AskBecomePass), Choices: []string{"false", "true"}},
	}
	reply, err := toolkitPrompt(decoder, encoder, "settings-form", map[string]any{"form": fields, "allow_back": true})
	if err != nil || reply == "" {
		return false, err
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(reply), &values); err != nil {
		return false, fmt.Errorf("decode toolkit settings: %w", err)
	}

	path := filepath.Join(dataDir, "settings.yml")
	existing, err := readSettingsMap(path)
	if err != nil {
		return false, err
	}
	for id, key := range map[string]string{
		"source": "inventory_source", "format": "inventory_format", "style": "inventory_style",
		"user": "default_user", "key": "ssh_private_key_file", "limit": "default_limit_mode",
	} {
		existing[key] = strings.TrimSpace(values[id])
	}
	for id, key := range map[string]string{"ask-pass": "ask_pass", "ask-become-pass": "ask_become_pass"} {
		if raw, supplied := values[id]; supplied {
			value, err := strconv.ParseBool(raw)
			if err != nil {
				return false, fmt.Errorf("invalid %s setting", id)
			}
			existing[key] = value
		}
	}
	updated, err := yaml.Marshal(existing)
	if err != nil {
		return false, fmt.Errorf("encode toolkit settings: %w", err)
	}
	if err := ansible.SaveInventory(path, string(updated)); err != nil {
		return false, fmt.Errorf("save toolkit settings: %w", err)
	}
	return true, nil
}
