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

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/wire"
	"gopkg.in/yaml.v3"
)

func readInventorySettings(decoder *json.Decoder, encoder *json.Encoder, dir, legacy string) (inventorySettings, error) {
	defaults := inventorySettings{
		InventoryFormat: ansible.InventoryFormatYAML,
		Bootstrap: ansible.BootstrapConfig{
			Username: "ansible", Shell: "/bin/bash", SudoersFileMode: "0440", Parallelism: 10, Timeout: "2m",
			CreateHome: true, ExcludeWindowsGuests: true, InstallAuthorizedKey: true, DryRunDefault: true,
		},
	}
	settings := defaults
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
	if err := openOwnedSecrets(decoder, encoder, dir, owned); err != nil {
		return settings, err
	}
	if bootstrap, ok := owned["bootstrap"].(map[string]any); ok && len(bootstrap) != 0 {
		if previous, ok := combined["bootstrap"].(map[string]any); ok {
			maps.Copy(previous, bootstrap)
			owned["bootstrap"] = previous
		}
	}
	maps.Copy(combined, owned)
	data, err := yaml.Marshal(combined)
	if err != nil {
		return settings, fmt.Errorf("encode toolkit settings: %w", err)
	}
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return settings, fmt.Errorf("invalid toolkit settings")
	}
	if settings.InventoryFormat == "" {
		settings.InventoryFormat = defaults.InventoryFormat
	}
	if settings.Bootstrap.Username == "" {
		settings.Bootstrap.Username = defaults.Bootstrap.Username
	}
	if settings.Bootstrap.Shell == "" {
		settings.Bootstrap.Shell = defaults.Bootstrap.Shell
	}
	if settings.Bootstrap.SudoersFileMode == "" {
		settings.Bootstrap.SudoersFileMode = defaults.Bootstrap.SudoersFileMode
	}
	if settings.Bootstrap.Timeout == "" {
		settings.Bootstrap.Timeout = defaults.Bootstrap.Timeout
	}
	if settings.Bootstrap.Parallelism <= 0 {
		settings.Bootstrap.Parallelism = defaults.Bootstrap.Parallelism
	}
	settings.SSHPrivateKeyFile = expandHomePath(strings.TrimSpace(settings.SSHPrivateKeyFile))
	settings.Bootstrap.SSHPublicKeyFile = expandHomePath(strings.TrimSpace(settings.Bootstrap.SSHPublicKeyFile))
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
	fields := []wire.FormField{
		{ID: "source", Label: "Inventory Source", Value: ansible.NormalizeInventorySource(settings.InventorySource),
			Choices: []string{ansible.InventorySourcePvetui, ansible.InventorySourceProxmox}},
		{ID: "format", Label: "Inventory Format", Value: ansible.NormalizeInventoryFormat(settings.InventoryFormat),
			Choices: []string{ansible.InventoryFormatYAML, ansible.InventoryFormatINI}},
		{ID: "style", Label: "Inventory Style", Value: ansible.NormalizeInventoryStyle(settings.InventoryStyle),
			Choices: []string{ansible.InventoryStyleCompact, ansible.InventoryStyleExpanded}},
		{ID: "user", Label: "Default SSH User", Value: settings.DefaultUser},
		{ID: "key", Label: "SSH Private Key", Value: settings.SSHPrivateKeyFile},
		{ID: "limit", Label: "Default Limit", Value: limitMode, Choices: limits},
		boolSetting("ask-pass", "Ask SSH Password", settings.AskPass),
		boolSetting("ask-become-pass", "Ask Become Password", settings.AskBecomePass),
		{ID: "password", Label: "New Default Password", Password: true},
		boolSetting("clear-password", "Clear Default Password", false),
		{ID: "extra-args", Label: "Extra Args", Value: strings.Join(settings.ExtraArgs, " ")},
		{ID: "inventory-vars", Label: "Inventory Vars (YAML)", Value: inventoryVarsYAML(settings.InventoryVars), Multiline: true},
		{ID: "env", Label: "Replace Env Vars (YAML)", Multiline: true},
	}
	values, err := promptSettings(decoder, encoder, "settings-form", fields)
	if err != nil || values == nil {
		return false, err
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
	if raw, ok := values["extra-args"]; ok {
		if err := protectSetting(decoder, encoder, dataDir, existing, "extra_args", append([]string{}, strings.Fields(raw)...)); err != nil {
			return false, err
		}
	}
	if raw, ok := values["inventory-vars"]; ok {
		vars, err := parseSettingMap(raw)
		if err != nil {
			return false, fmt.Errorf("invalid inventory variables: %w", err)
		}
		if err := protectSetting(decoder, encoder, dataDir, existing, "inventory_vars", vars); err != nil {
			return false, err
		}
	}
	if raw := strings.TrimSpace(values["env"]); raw != "" {
		vars, err := parseSettingMap(raw)
		if err != nil {
			return false, fmt.Errorf("invalid environment variables: %w", err)
		}
		if err := protectSetting(decoder, encoder, dataDir, existing, "env", vars); err != nil {
			return false, err
		}
	}
	if err := setPassword(decoder, encoder, dataDir, existing, "default_password", values); err != nil {
		return false, err
	}
	return saveSettings(path, existing)
}

func promptSettings(decoder *json.Decoder, encoder *json.Encoder, field string, fields []wire.FormField) (map[string]string, error) {
	return promptForm(decoder, encoder, field, "", "Save", fields)
}

func promptForm(decoder *json.Decoder, encoder *json.Encoder, field, title, submit string, fields []wire.FormField) (map[string]string, error) {
	reply, err := toolkitPrompt(decoder, encoder, field, map[string]any{"title": title, "form": fields, "submit_label": submit, "allow_back": true})
	if err != nil || reply == "" {
		return nil, err
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(reply), &values); err != nil {
		return nil, fmt.Errorf("decode toolkit form: %w", err)
	}
	return values, nil
}

func boolSetting(id, label string, enabled bool) wire.FormField {
	return wire.FormField{ID: id, Label: label, Value: strconv.FormatBool(enabled), Checkbox: true}
}

func inventoryVarsYAML(vars map[string]string) string {
	if len(vars) == 0 {
		return ""
	}
	data, _ := yaml.Marshal(vars)
	return strings.TrimSpace(string(data))
}

func parseSettingMap(raw string) (map[string]string, error) {
	var values map[string]string
	if err := yaml.Unmarshal([]byte(raw), &values); err != nil {
		return nil, fmt.Errorf("enter a YAML mapping of names to values")
	}
	for key := range values {
		if key == "" || strings.TrimSpace(key) != key {
			return nil, fmt.Errorf("names must be nonempty and have no surrounding spaces")
		}
	}
	if values == nil {
		values = make(map[string]string)
	}
	return values, nil
}

func setPassword(decoder *json.Decoder, encoder *json.Encoder, dir string, section map[string]any, key string, values map[string]string) error {
	password := strings.TrimSpace(values["password"])
	if values["clear-password"] == "true" {
		if password != "" {
			return fmt.Errorf("choose either a new password or clear the password")
		}
		delete(section, key+"_protected")
		section[key] = ""
	} else if password != "" {
		return protectSetting(decoder, encoder, dir, section, key, password)
	}
	return nil
}

func hostSettingOperation(decoder *json.Decoder, encoder *json.Encoder, id, operation, value string) (string, error) {
	request := map[string]any{"type": "host_request", "id": id, "operation": operation, "value": value}
	if err := encoder.Encode(request); err != nil {
		return "", fmt.Errorf("send %s request: %w", operation, err)
	}
	var result string
	if err := readToolkitResponse(decoder, id, &result); err != nil {
		return "", err
	}
	return result, nil
}

func protectSetting(decoder *json.Decoder, encoder *json.Encoder, dir string, fields map[string]any, key string, value any) error {
	_ = dir
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s setting: %w", key, err)
	}
	protected, err := hostSettingOperation(decoder, encoder, "protect-"+key, wire.SettingsProtectOperation, string(encoded))
	if err != nil {
		return fmt.Errorf("protect %s setting: %w", key, err)
	}
	delete(fields, key)
	fields[key+"_protected"] = protected
	return nil
}

func openOwnedSecrets(decoder *json.Decoder, encoder *json.Encoder, dir string, owned map[string]any) error {
	_ = dir
	bootstrap, _ := owned["bootstrap"].(map[string]any)
	for _, item := range []struct {
		key    string
		fields map[string]any
	}{
		{"default_password", owned}, {"password", bootstrap}, {"env", owned}, {"inventory_vars", owned}, {"extra_args", owned},
	} {
		key, fields := item.key, item.fields
		if fields == nil {
			continue
		}
		if _, manual := fields[key]; manual {
			continue
		}
		protected, ok := fields[key+"_protected"].(string)
		if !ok {
			continue
		}
		text, err := hostSettingOperation(decoder, encoder, "unprotect-"+key, wire.SettingsUnprotectOperation, protected)
		if err != nil {
			return fmt.Errorf("open %s setting: %w", key, err)
		}
		var value any
		if err := json.Unmarshal([]byte(text), &value); err != nil {
			return fmt.Errorf("invalid protected %s setting", key)
		}
		fields[key] = value
	}
	return nil
}

func saveSettings(path string, existing map[string]any) (bool, error) {
	updated, err := yaml.Marshal(existing)
	if err != nil {
		return false, fmt.Errorf("encode toolkit settings: %w", err)
	}
	if err := ansible.SaveInventory(path, string(updated)); err != nil {
		return false, fmt.Errorf("save toolkit settings: %w", err)
	}
	return true, nil
}
