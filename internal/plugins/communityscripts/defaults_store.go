package communityscripts

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
)

// LoadProfileDefaults reads plugin settings, seeding them from legacy profile settings on first use.
func LoadProfileDefaults(cfg *config.Config, profile string) (config.CommunityScriptDefaults, error) {
	if profile == "" {
		profile = cfg.ActiveProfile
	}
	return LoadProfileDefaultsAt(filepath.Dir(config.GetDefaultConfigPath()), profile, cfg.ResolveCommunityScriptDefaults(profile))
}

// LoadProfileDefaultsAt loads or migrates settings using the host configuration directory.
func LoadProfileDefaultsAt(configDir, profile string, legacy config.CommunityScriptDefaults) (config.CommunityScriptDefaults, error) {
	path := profileDefaultsPath(configDir, profile)
	defaults, err := readProfileDefaults(path)
	if !os.IsNotExist(err) {
		return defaults, err
	}
	if legacy == (config.CommunityScriptDefaults{}) {
		return legacy, nil
	}
	if err := writeProfileDefaults(path, legacy, true); err != nil {
		return defaults, err
	}
	return readProfileDefaults(path)
}

// SaveProfileDefaults saves a profile's settings, including an explicit reset.
func SaveProfileDefaults(profile string, defaults config.CommunityScriptDefaults) error {
	return SaveProfileDefaultsAt(filepath.Dir(config.GetDefaultConfigPath()), profile, defaults)
}

// SaveProfileDefaultsAt saves profile settings in the plugin data directory.
func SaveProfileDefaultsAt(configDir, profile string, defaults config.CommunityScriptDefaults) error {
	return writeProfileDefaults(profileDefaultsPath(configDir, profile), defaults, false)
}

func profileDefaultsPath(configDir, profile string) string {
	name := hex.EncodeToString([]byte(profile))
	return filepath.Join(configDir, "plugin-data", PluginID, "profiles", name+".json")
}

func readProfileDefaults(path string) (config.CommunityScriptDefaults, error) {
	var defaults config.CommunityScriptDefaults
	data, err := os.ReadFile(path) // #nosec G304 -- path is derived from the encoded profile name.
	if err != nil {
		return defaults, err
	}
	if err := json.Unmarshal(data, &defaults); err != nil {
		return defaults, fmt.Errorf("decode Community Scripts defaults: %w", err)
	}
	return defaults, nil
}

func writeProfileDefaults(path string, defaults config.CommunityScriptDefaults, seed bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create Community Scripts settings directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".defaults-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	err = json.NewEncoder(file).Encode(defaults)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if seed {
		if err := os.Link(file.Name(), path); err != nil && !os.IsExist(err) {
			return fmt.Errorf("migrate Community Scripts defaults: %w", err)
		}
		return nil
	}
	return os.Rename(file.Name(), path)
}

// ParseDefaultsForm validates values collected from the Community Scripts defaults editor.
func ParseDefaultsForm(encoded string) (config.CommunityScriptDefaults, error) {
	var values map[string]string
	if err := json.Unmarshal([]byte(encoded), &values); err != nil {
		return config.CommunityScriptDefaults{}, fmt.Errorf("decode defaults form: %w", err)
	}
	defaults := config.CommunityScriptDefaults{
		Bridge:           strings.TrimSpace(values["bridge"]),
		DNSServers:       strings.TrimSpace(values["dns"]),
		SearchDomain:     strings.TrimSpace(values["domain"]),
		SSHPublicKeyFile: strings.TrimSpace(values["keyfile"]),
		TemplateStorage:  strings.TrimSpace(values["template"]),
		ContainerStorage: strings.TrimSpace(values["storage"]),
		IPv4:             values["ipv4"],
		IPv6:             values["ipv6"],
	}
	if defaults.IPv4 == "Upstream default" {
		defaults.IPv4 = ""
	}
	if defaults.IPv6 == "Upstream default" {
		defaults.IPv6 = ""
	}
	if value := strings.TrimSpace(values["vlan"]); value != "" {
		tag, err := strconv.Atoi(value)
		if err != nil || tag < 1 || tag > 4094 {
			return defaults, fmt.Errorf("VLAN tag must be blank or a whole number between 1 and 4094")
		}
		defaults.VLAN = tag
	}
	switch values["ssh"] {
	case "Enabled", "Disabled":
		on := values["ssh"] == "Enabled"
		defaults.SSH = &on
	}
	_, _, err := ProfileInstallEnv(defaults, nil)
	return defaults, err
}
