package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestImportLegacyPluginSettingsIsSealedAndConfigScoped(t *testing.T) {
	dir := t.TempDir()
	ageDir := filepath.Join(dir, "keys")
	sealed, err := EncryptFieldAt(ageDir, "example-secret")
	if err != nil {
		t.Fatal(err)
	}
	cfg := NewConfig()
	cfg.AgeDir = ageDir
	t.Cleanup(func() { SetAgeDirOverride("") })
	path := filepath.Join(dir, "pvetui.yml")
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := cfg.MergeWithFile(path); err != nil {
			t.Fatal(err)
		}
	}
	write(path, "plugins:\n  example:\n    password: "+sealed+"\n    options:\n      enabled: false\n  other:\n    value: unrelated\n")
	saved, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), sealed) || strings.Contains(string(saved), "example-secret") {
		t.Fatal("round trip did not retain opaque ciphertext")
	}
	write(path, string(saved))
	packageDir := filepath.Join(dir, "example")
	get := func() string {
		t.Helper()
		got, err := cfg.ImportLegacyPluginSettings(packageDir, []string{"password"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// The on-disk directory here represents the package named example.
	want := get()
	if !strings.Contains(want, "example-secret") || !strings.Contains(want, "enabled: false") || strings.Contains(want, "unrelated") {
		t.Fatal("migration did not retain the requested settings")
	}
	matches, err := filepath.Glob(filepath.Join(packageDir, "legacy-settings", "*.age"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected one sealed snapshot, got %v (%v)", matches, err)
	}
	// #nosec G304 -- The sole snapshot path comes from the test-owned directory.
	raw, err := os.ReadFile(matches[0])
	if err != nil || !isEncrypted(string(raw)) || strings.Contains(string(raw), "example-secret") {
		t.Fatal("snapshot is absent or unprotected")
	}
	write(path, "plugins:\n  enabled: [example]\n")
	if got := get(); got != want {
		t.Fatal("existing snapshot was lost after legacy settings were removed")
	}
	write(filepath.Join(dir, "alternate.yml"), "plugins:\n  example:\n    options:\n      enabled: true\n")
	got := get()
	if !strings.Contains(got, "enabled: true") || strings.Contains(got, "example-secret") {
		t.Fatal("alternate config inherited another config's settings")
	}
}

func TestConcurrentPluginSnapshotEncryptionUsesOneIdentity(t *testing.T) {
	dir := t.TempDir()
	type attempt struct {
		ciphertext string
		err        error
	}
	results := make(chan attempt, 8)
	for range cap(results) {
		go func() {
			data, err := EncryptFieldAt(dir, "migration")
			results <- attempt{ciphertext: data, err: err}
		}()
	}
	for range cap(results) {
		result := <-results
		if result.err != nil {
			t.Error(result.err)
			continue
		}
		plaintext, err := DecryptFieldAt(dir, result.ciphertext)
		if err != nil || plaintext != "migration" {
			t.Errorf("concurrent snapshot cannot be read: %v", err)
		}
	}
}
