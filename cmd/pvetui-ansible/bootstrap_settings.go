package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/wire"
)

func editBootstrapSettings(decoder *json.Decoder, encoder *json.Encoder, dir string, settings ansible.BootstrapConfig) (bool, error) {
	uid := ""
	if settings.UID > 0 {
		uid = strconv.Itoa(settings.UID)
	}
	fields := []wire.FormField{
		boolSetting("enabled", "Enabled", settings.Enabled),
		{ID: "username", Label: "Username", Value: settings.Username},
		{ID: "uid", Label: "UID", Value: uid},
		{ID: "shell", Label: "Shell", Value: settings.Shell},
		boolSetting("create-home", "Create Home", settings.CreateHome),
		boolSetting("exclude-windows", "Exclude Windows Guests", settings.ExcludeWindowsGuests),
		{ID: "public-key", Label: "SSH Public Key File", Value: settings.SSHPublicKeyFile},
		boolSetting("install-key", "Install Authorized Key", settings.InstallAuthorizedKey),
		boolSetting("set-password", "Set Password", settings.SetPassword),
		{ID: "password", Label: "New Password", Password: true},
		boolSetting("clear-password", "Clear Password", false),
		boolSetting("sudo", "Grant Sudo NOPASSWD", settings.GrantSudoNOPASSWD),
		{ID: "sudoers-mode", Label: "Sudoers File Mode", Value: settings.SudoersFileMode},
		boolSetting("dry-run", "Dry Run Default", settings.DryRunDefault),
		{ID: "parallelism", Label: "Parallelism", Value: strconv.Itoa(settings.Parallelism)},
		{ID: "timeout", Label: "Timeout", Value: settings.Timeout},
		boolSetting("fail-fast", "Fail Fast", settings.FailFast),
	}
	values, err := promptSettings(decoder, encoder, "bootstrap-settings", fields)
	if err != nil || values == nil {
		return false, err
	}
	path := filepath.Join(dir, "settings.yml")
	owned, err := readSettingsMap(path)
	if err != nil {
		return false, err
	}
	bootstrap, _ := owned["bootstrap"].(map[string]any)
	if bootstrap == nil {
		bootstrap = make(map[string]any)
	}
	if err := updateBootstrapSettings(decoder, encoder, dir, bootstrap, values, settings.Password); err != nil {
		return false, err
	}
	owned["bootstrap"] = bootstrap
	return saveSettings(path, owned)
}

func updateBootstrapSettings(decoder *json.Decoder, encoder *json.Encoder, dir string, bootstrap map[string]any, values map[string]string, currentPassword string) error {
	if strings.TrimSpace(values["username"]) == "" {
		return fmt.Errorf("bootstrap username is required")
	}
	uid := 0
	if raw := strings.TrimSpace(values["uid"]); raw != "" {
		var err error
		uid, err = strconv.Atoi(raw)
		if err != nil || uid <= 0 {
			return fmt.Errorf("UID must be a positive integer or blank")
		}
	}
	parallelism, err := strconv.Atoi(strings.TrimSpace(values["parallelism"]))
	if err != nil || parallelism <= 0 {
		return fmt.Errorf("parallelism must be a positive integer")
	}
	duration := strings.TrimSpace(values["timeout"])
	if duration == "" {
		duration = "2m"
	}
	if timeout, err := time.ParseDuration(duration); err != nil || timeout <= 0 {
		return fmt.Errorf("timeout must be a positive duration")
	}
	password := strings.TrimSpace(values["password"])
	if values["set-password"] == "true" && (values["clear-password"] == "true" || password == "" && currentPassword == "") {
		return fmt.Errorf("a password is required when Set Password is enabled")
	}
	for id, key := range map[string]string{
		"enabled": "enabled", "create-home": "create_home", "exclude-windows": "exclude_windows_guests",
		"install-key": "install_authorized_key", "set-password": "set_password", "sudo": "grant_sudo_nopasswd",
		"dry-run": "dry_run_default", "fail-fast": "fail_fast",
	} {
		value, err := strconv.ParseBool(values[id])
		if err != nil {
			return fmt.Errorf("invalid %s setting", id)
		}
		bootstrap[key] = value
	}
	for id, key := range map[string]string{"username": "username", "shell": "shell", "public-key": "ssh_public_key_file", "sudoers-mode": "sudoers_file_mode"} {
		bootstrap[key] = strings.TrimSpace(values[id])
	}
	bootstrap["uid"], bootstrap["parallelism"], bootstrap["timeout"] = uid, parallelism, duration
	return setPassword(decoder, encoder, dir, bootstrap, "password", values)
}
