package extensions

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func bundleTestEntries(t *testing.T) []packageEntry {
	t.Helper()
	entries := nativePackageEntries(t)
	for _, entry := range entries {
		entry.name = strings.ReplaceAll(entry.name, "demo", "example")
		if strings.HasSuffix(entry.name, "/manifest.json") {
			entry.data = []byte(strings.ReplaceAll(string(entry.data), `"id":"demo"`, `"id":"example"`))
		}
		entries = append(entries, entry)
	}
	return entries
}

func TestInstallBundleVerifiesAllPackagesBeforeActivation(t *testing.T) {
	entries := bundleTestEntries(t)
	for _, tt := range []struct {
		name     string
		entries  []packageEntry
		want     string
		existing bool
	}{
		{name: "missing executable in second package", entries: entries[:3], want: "must contain"},
		{name: "existing second package", entries: entries, existing: true, want: "already installed"},
		{name: "both packages", entries: entries},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "plugins with spaces")
			if tt.existing {
				raw, digest := makePackageZIP(t, entries[2:])
				if _, err := InstallPackage(root, "example", bytes.NewReader(raw), digest); err != nil {
					t.Fatal(err)
				}
			}
			raw, digest := makePackageZIP(t, tt.entries)
			manifests, err := InstallBundle(root, bytes.NewReader(raw), digest)
			if tt.want != "" {
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("install bundle = %v, wanted %q", err, tt.want)
				}
				if _, err := os.Stat(filepath.Join(root, "demo")); !os.IsNotExist(err) {
					t.Fatalf("first package was activated despite failure: %v", err)
				}
				if tt.existing {
					if _, err := ReadManifest(filepath.Join(root, "example")); err != nil {
						t.Fatalf("existing package did not survive: %v", err)
					}
				}
				return
			}
			if err != nil || len(manifests) != 2 || manifests[0].ID != "demo" || manifests[1].ID != "example" {
				t.Fatalf("install bundle = %v, %v", manifests, err)
			}
			found, invalid, err := Discover(root)
			if err != nil || len(invalid) != 0 || len(found) != 2 {
				t.Fatalf("discover = %v, %v, %v", found, invalid, err)
			}
		})
	}
}

func TestActivateBundleRevertsEarlierMove(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	first := filepath.Join(stage, "demo")
	if err := os.Mkdir(first, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := activateBundle(stage, root, []string{"demo", "missing"}); err == nil {
		t.Fatal("missing package unexpectedly activated")
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("first package was not moved back to staging: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "demo")); !os.IsNotExist(err) {
		t.Fatalf("bundle left a partial install: %v", err)
	}
}
