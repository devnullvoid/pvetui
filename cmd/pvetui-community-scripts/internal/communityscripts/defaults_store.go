package communityscripts

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoadProfileDefaultsAt loads or migrates settings in the package data directory.
func LoadProfileDefaultsAt(dataDir, profile, legacyYAML string) (ProfileDefaults, error) {
	if !filepath.IsAbs(dataDir) {
		return ProfileDefaults{}, fmt.Errorf("profile defaults require an absolute plugin data directory")
	}
	path := profileDefaultsPath(dataDir, profile)
	defaults, err := readProfileDefaults(path)
	if !os.IsNotExist(err) {
		return defaults, err
	}
	var legacy ProfileDefaults
	if err := yaml.Unmarshal([]byte(legacyYAML), &legacy); err != nil {
		return defaults, fmt.Errorf("decode legacy profile defaults: %w", err)
	}
	if legacy == (ProfileDefaults{}) {
		return legacy, nil
	}
	if err := writeProfileDefaults(path, legacy, true); err != nil {
		return defaults, err
	}
	return readProfileDefaults(path)
}

// SaveProfileDefaultsAt saves profile settings in the plugin data directory.
func SaveProfileDefaultsAt(dataDir, profile string, defaults ProfileDefaults) error {
	if !filepath.IsAbs(dataDir) {
		return fmt.Errorf("profile defaults require an absolute plugin data directory")
	}
	return writeProfileDefaults(profileDefaultsPath(dataDir, profile), defaults, false)
}

func profileDefaultsPath(dataDir, profile string) string {
	name := hex.EncodeToString([]byte(profile))
	return filepath.Join(dataDir, "profiles", name+".json")
}

func readProfileDefaults(path string) (ProfileDefaults, error) {
	var defaults ProfileDefaults
	data, err := os.ReadFile(path) // #nosec G304 -- path is derived from the encoded profile name.
	if err != nil {
		return defaults, err
	}
	if err := json.Unmarshal(data, &defaults); err != nil {
		return defaults, fmt.Errorf("decode Community Scripts defaults: %w", err)
	}
	return defaults, nil
}

func writeProfileDefaults(path string, defaults ProfileDefaults, seed bool) error {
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
func ParseDefaultsForm(encoded string) (ProfileDefaults, error) {
	var values map[string]string
	if err := json.Unmarshal([]byte(encoded), &values); err != nil {
		return ProfileDefaults{}, fmt.Errorf("decode defaults form: %w", err)
	}
	defaults := ProfileDefaults{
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
