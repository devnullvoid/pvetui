package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testResponseStream(t *testing.T, frames ...map[string]any) *json.Decoder {
	t.Helper()
	var lines []string
	for _, frame := range frames {
		data, err := json.Marshal(frame)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, string(data))
	}
	return json.NewDecoder(strings.NewReader(strings.Join(lines, "\n")))
}

func testHostResponse(id string, result any) map[string]any {
	return map[string]any{"type": "host_response", "id": id, "result": result}
}

func TestEditSettingsKeepsExistingToolOptions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yml")
	const settings = "community_proxmox:\n  want_facts: true\nenv:\n  ANSIBLE_HOST_KEY_CHECKING: 'True'\n"
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := testResponseStream(t)
	initial, err := readInventorySettings(empty, json.NewEncoder(io.Discard), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(`{"type":"host_response","id":"settings-form","result":"{\"source\":\"community_proxmox\",\"format\":\"yaml\",\"style\":\"compact\",\"user\":\"ansible\",\"key\":\"\",\"limit\":\"selection\"}"}`))
	saved, err := editSettings(decoder, json.NewEncoder(io.Discard), dir, initial)
	if err != nil || !saved {
		t.Fatalf("edit saved=%v (%v)", saved, err)
	}
	got, err := readInventorySettings(testResponseStream(t), json.NewEncoder(io.Discard), dir, "")
	if err != nil || got.InventorySource != "community_proxmox" || !got.CommunityProxmox.WantFacts ||
		got.DefaultUser != "ansible" || got.Env["ANSIBLE_HOST_KEY_CHECKING"] != "True" {
		t.Fatalf("unexpected saved settings (%v)", err)
	}
}

func TestPluginSettingsOverrideMigratedSettings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.yml"), []byte("inventory_format: yaml\nask_pass: false\nenv: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const legacy = "inventory_format: ini\ndefault_user: legacy-user\nask_pass: true\nenv:\n  EXTRA: yes\nbootstrap:\n  create_home: false\n"
	settings, err := readInventorySettings(testResponseStream(t), json.NewEncoder(io.Discard), dir, legacy)
	if err != nil || settings.InventoryFormat != "yaml" || settings.DefaultUser != "legacy-user" || settings.AskPass ||
		len(settings.Env) != 0 || settings.Bootstrap.CreateHome || !settings.Bootstrap.ExcludeWindowsGuests {
		t.Fatalf("unexpected migration overlay (%v)", err)
	}
}

func TestSettingsProtectEditedSecrets(t *testing.T) {
	dir := t.TempDir()
	const password = "age1:literal-password" // #nosec G101 -- Synthetic password testing the literal encryption prefix.
	const envSecret = "test-tool-secret"
	values := map[string]string{
		"source": "pvetui", "format": "yaml", "style": "compact",
		"ask-pass": "true", "ask-become-pass": "false", "password": password,
		"env": "DEMO_KEY: " + envSecret, "inventory-vars": "ansible_var: demo",
		"extra-args": "--verbose",
	}
	reply, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	decoder := testResponseStream(t,
		testHostResponse("settings-form", string(reply)),
		testHostResponse("protect-extra_args", "enc-extra-args"),
		testHostResponse("protect-inventory_vars", "enc-inventory-vars"),
		testHostResponse("protect-env", "enc-env"),
		testHostResponse("protect-default_password", "enc-default-password"),
	)
	saved, err := editSettings(decoder, json.NewEncoder(io.Discard), dir, inventorySettings{})
	if err != nil || !saved {
		t.Fatalf("edit saved=%v (%v)", saved, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "settings.yml")) // #nosec G304 -- The settings path is in the test directory.
	if err != nil || strings.Contains(string(raw), password) || strings.Contains(string(raw), envSecret) {
		t.Fatalf("expected protected settings on disk (%v)", err)
	}
	settings, err := readInventorySettings(testResponseStream(t,
		testHostResponse("unprotect-default_password", `"age1:literal-password"`),
		testHostResponse("unprotect-env", `{"DEMO_KEY":"test-tool-secret"}`),
		testHostResponse("unprotect-inventory_vars", `{"ansible_var":"demo"}`),
		testHostResponse("unprotect-extra_args", `["--verbose"]`),
	), json.NewEncoder(io.Discard), dir, "env: {LEGACY: old}")
	if err != nil || settings.DefaultPassword != password || settings.Env["DEMO_KEY"] != envSecret ||
		len(settings.Env) != 1 || settings.InventoryVars["ansible_var"] != "demo" || len(settings.ExtraArgs) != 1 {
		t.Fatalf("protected settings did not reload (%v)", err)
	}
}

func TestBootstrapSettingsCanClearPasswordAndRetainLegacyFields(t *testing.T) {
	dir := t.TempDir()
	values := map[string]string{
		"username": "automation", "parallelism": "4", "timeout": "1m", "enabled": "true",
		"create-home": "false", "exclude-windows": "true", "install-key": "true",
		"set-password": "false", "sudo": "false", "dry-run": "true", "fail-fast": "false", "clear-password": "true",
	}
	owned := make(map[string]any)
	if err := updateBootstrapSettings(testResponseStream(t), json.NewEncoder(io.Discard), dir, owned, values, "legacy-password"); err != nil {
		t.Fatal(err)
	}
	if saved, err := saveSettings(filepath.Join(dir, "settings.yml"), map[string]any{"bootstrap": owned}); err != nil || !saved {
		t.Fatalf("bootstrap save=%v (%v)", saved, err)
	}
	settings, err := readInventorySettings(testResponseStream(t), json.NewEncoder(io.Discard), dir, "bootstrap:\n  password: legacy-password\n")
	if err != nil || settings.Bootstrap.Password != "" || settings.Bootstrap.CreateHome || !settings.Bootstrap.DryRunDefault ||
		settings.Bootstrap.Username != "automation" || settings.Bootstrap.Parallelism != 4 {
		t.Fatalf("bootstrap settings did not reload (%v)", err)
	}
}
