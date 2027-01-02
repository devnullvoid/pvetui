package config

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxLegacySettingsBytes = 256 << 10

// ImportLegacyPluginSettings returns the installed package's former configuration.
// The first successful read is saved as a sealed snapshot scoped to the config file.
func (c *Config) ImportLegacyPluginSettings(dataDir string, secretFields []string) (string, error) {
	if c.legacySettingsSource == "" {
		return "", nil
	}
	ageDir := c.AgeDir
	if ageDir == "" {
		ageDir = getConfigDir()
	}
	path := filepath.Join(dataDir, "legacy-settings", fmt.Sprintf("%x.age", sha256.Sum256([]byte(c.legacySettingsSource))))
	value, err := readSealedSettings(ageDir, path)
	if !os.IsNotExist(err) {
		return value, err
	}
	source, ok := c.legacyPluginSettings[filepath.Base(dataDir)].(map[string]any)
	if !ok || len(source) == 0 {
		return "", nil
	}
	data, err := yaml.Marshal(source)
	if err != nil || len(data) > maxLegacySettingsBytes {
		return "", fmt.Errorf("cannot import legacy plugin settings")
	}

	var settings map[string]any
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return "", fmt.Errorf("decode legacy plugin settings")
	}
	for _, key := range secretFields {
		if err := decryptLegacySetting(ageDir, settings, key); err != nil {
			return "", err
		}
	}
	data, err = yaml.Marshal(settings)
	if err != nil || len(data) > maxLegacySettingsBytes {
		return "", fmt.Errorf("cannot encode imported plugin settings")
	}
	sealed, err := EncryptFieldAt(ageDir, string(data))
	if err != nil {
		return "", fmt.Errorf("protect legacy plugin settings: %w", err)
	}
	if err := writePrivateOnce(path, sealed); err != nil && !os.IsExist(err) {
		return "", fmt.Errorf("store legacy plugin settings: %w", err)
	}
	return readSealedSettings(ageDir, path)
}

func decryptLegacySetting(ageDir string, settings map[string]any, key string) error {
	path := strings.Split(key, ".")
	for _, part := range path[:len(path)-1] {
		settings, _ = settings[part].(map[string]any)
	}
	field := path[len(path)-1]
	value, ok := settings[field].(string)
	if !ok {
		return nil
	}
	decoded, err := DecryptFieldAt(ageDir, value)
	if err != nil {
		return fmt.Errorf("decrypt legacy plugin setting %q: %w", key, err)
	}
	settings[field] = decoded
	return nil
}

func readSealedSettings(ageDir, path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > 2*maxLegacySettingsBytes {
		return "", fmt.Errorf("invalid sealed plugin settings file")
	}
	file, err := os.Open(path) // #nosec G304 -- Fixed filename derived from the config path.
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, 2*maxLegacySettingsBytes+1))
	if err != nil {
		return "", fmt.Errorf("read legacy plugin settings: %w", err)
	}
	if len(data) > 2*maxLegacySettingsBytes || !isEncrypted(string(data)) {
		return "", fmt.Errorf("invalid sealed plugin settings")
	}
	value, err := DecryptFieldAt(ageDir, string(data))
	if err != nil {
		return "", fmt.Errorf("open legacy plugin settings: %w", err)
	}
	return value, nil
}

// writePrivateOnce publishes a private file without replacing a concurrent writer's file.
func writePrivateOnce(path, contents string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".pvetui-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, writeErr := file.WriteString(contents)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(file.Name(), path)
}
