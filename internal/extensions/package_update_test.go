package extensions

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegistryPackageUpdatePreservesInstalledState(t *testing.T) {
	work := t.TempDir()
	root := filepath.Join(work, "plugins")
	active := filepath.Join(root, "demo")
	data := pluginDataDir(active)
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(data, "settings")
	if err := os.WriteFile(settings, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	first := packageReceipt{Version: "1.0.0", Index: "https://registry.test/index", Repository: "https://github.com/example/demo"}
	second := first
	second.Version = "1.1.0"
	entries := nativePackageEntries(t)
	raw, digest := makePackageZIP(t, entries)
	if _, err := installPackage(root, "demo", bytes.NewReader(raw), digest, &first, false); err != nil {
		t.Fatal(err)
	}
	entries[0].data = []byte(strings.Replace(installTestManifest, "Demo", "Demo Update", 1))
	newZIP, newDigest := makePackageZIP(t, entries)
	foreign := second
	foreign.Repository = "https://github.com/other/demo"

	for _, tc := range []struct {
		receipt packageReceipt
		digest  string
		want    string
	}{
		{first, newDigest, "not newer"},
		{foreign, newDigest, "original registry and source repository"},
		{second, strings.Repeat("0", 64), "checksum mismatch"},
	} {
		_, err := installPackage(root, "demo", bytes.NewReader(newZIP), tc.digest, &tc.receipt, true)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("update with %+v returned %v", tc, err)
		}
		got, err := ReadManifest(active)
		if err != nil || got.Name != "Demo" {
			t.Fatalf("previous package lost: %v, %v", got, err)
		}
	}
	if _, err := installPackage(root, "demo", bytes.NewReader(newZIP), newDigest, &second, true); err != nil {
		t.Fatal(err)
	}
	got, err := ReadManifest(active)
	if err != nil || got.Name != "Demo Update" {
		t.Fatalf("updated package: %v, %v", got, err)
	}
	if err := checkPackageUpdate(active, second); err == nil || !strings.Contains(err.Error(), "not newer") {
		t.Fatalf("installed receipt did not advance: %v", err)
	}
	persisted, err := os.ReadFile(settings) // #nosec G304 -- settings is a fixture inside t.TempDir.
	if err != nil || string(persisted) != "keep" {
		t.Fatalf("update changed plugin data: %q, %v", persisted, err)
	}
}

func TestPackageActivationRollbackAndRecovery(t *testing.T) {
	root := t.TempDir()
	active := filepath.Join(root, "demo")
	backup := filepath.Join(root, ".previous-demo")
	if err := os.Mkdir(active, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := activatePackage(filepath.Join(root, "missing"), active, backup, true); err == nil {
		t.Fatal("missing stage unexpectedly activated")
	}
	if _, err := os.Stat(active); err != nil {
		t.Fatalf("previous package not restored: %v", err)
	}
	if _, err := os.Lstat(backup); !os.IsNotExist(err) {
		t.Fatalf("backup left after rollback: %v", err)
	}
	if err := os.Rename(active, backup); err != nil {
		t.Fatal(err)
	}
	if err := recoverPackage(active, backup); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(active); err != nil {
		t.Fatalf("interrupted package not recovered: %v", err)
	}
}

func TestPackageLockExcludesConcurrentOperations(t *testing.T) {
	root := t.TempDir()
	first, err := lockPackageDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lockPackageDirectory(root)
	if err == nil {
		_ = second.Close()
		t.Error("concurrent package mutation acquired the lock")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	third, err := lockPackageDirectory(root)
	if err != nil {
		t.Fatalf("lock was not released on close: %v", err)
	}
	_ = third.Close()
}
