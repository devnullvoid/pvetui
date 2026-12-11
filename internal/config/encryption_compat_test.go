package config

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestLegacyAgeConfigRoundTrip(t *testing.T) {
	for _, withRecipient := range []bool{true, false} {
		name := "without recipient file"
		if withRecipient {
			name = "with recipient file"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			SetAgeDirOverride(dir)
			t.Cleanup(func() { SetAgeDirOverride("") })

			identity, err := age.GenerateX25519Identity() //nolint:staticcheck // SA1019: Generate a legacy identity independently of the config writer.
			require.NoError(t, err)
			identityPath := filepath.Join(dir, identityFileName)
			require.NoError(t, os.WriteFile(identityPath, []byte(identity.String()), 0o600))
			if withRecipient {
				require.NoError(t, os.WriteFile(filepath.Join(dir, recipientFileName), []byte(identity.Recipient().String()), 0o600))
			}
			var legacy bytes.Buffer
			writer, err := age.Encrypt(&legacy, identity.Recipient())
			require.NoError(t, err)
			_, err = writer.Write([]byte("old-value"))
			require.NoError(t, err)
			require.NoError(t, writer.Close())

			path := filepath.Join(dir, "config.yml")
			cfg := &Config{AgeDir: dir}
			cfg.SetDefaults()
			cfg.Profiles = map[string]ProfileConfig{"fixture": {
				Addr: "https://example.invalid", TokenSecret: encryptionPrefix + base64.StdEncoding.EncodeToString(legacy.Bytes()),
			}}
			fixture, err := yaml.Marshal(cfg)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, fixture, 0o600))
			loaded := &Config{AgeDir: dir}
			require.NoError(t, loaded.MergeWithFile(path))
			profile := loaded.Profiles["fixture"]
			require.Equal(t, "old-value", profile.TokenSecret)
			profile.TokenSecret = "new-value"
			loaded.Profiles["fixture"] = profile
			require.NoError(t, SaveConfigFile(loaded, path))

			saved, err := os.ReadFile(path)
			require.NoError(t, err)
			var disk Config
			require.NoError(t, yaml.Unmarshal(saved, &disk))
			require.True(t, isEncrypted(disk.Profiles["fixture"].TokenSecret))
			reloaded := &Config{AgeDir: dir}
			require.NoError(t, reloaded.MergeWithFile(path))
			require.Equal(t, "new-value", reloaded.Profiles["fixture"].TokenSecret)
			savedIdentity, err := os.ReadFile(identityPath)
			require.NoError(t, err)
			require.Equal(t, identity.String(), string(savedIdentity))
		})
	}
}
