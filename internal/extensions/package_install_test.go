package extensions

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const installTestManifest = `{"protocol_version":1,"id":"demo","name":"Demo","actions":[{"id":"show","label":"Show","scope":"global"}]}`

type packageEntry struct {
	name string
	data []byte
	mode fs.FileMode
}

func makePackageZIP(t *testing.T, entries []packageEntry) ([]byte, string) {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name}
		header.SetMode(entry.mode)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes(), fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))
}

func nativePackageEntries(t *testing.T) []packageEntry {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(path) // #nosec G304 -- path is the test executable.
	if err != nil {
		t.Fatal(err)
	}
	// The platform verifier uses the leading headers of an actual test binary.
	return []packageEntry{
		{name: "demo/manifest.json", data: []byte(installTestManifest), mode: 0o644},
		{name: "demo/" + executableName("pvetui-plugin-demo"), data: file[:min(4096, len(file))], mode: 0o755},
	}
}

func TestInstallRemovePackagePreservesData(t *testing.T) {
	work := t.TempDir()
	root := filepath.Join(work, "packages with spaces")
	data := filepath.Join(pluginDataDir(filepath.Join(root, "demo")), "settings")
	if err := os.MkdirAll(filepath.Dir(data), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(data, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries := append(nativePackageEntries(t), packageEntry{name: "demo/LICENSE", data: []byte("Test license"), mode: 0o644})
	raw, digest := makePackageZIP(t, entries)
	install := func() {
		t.Helper()
		manifest, err := InstallPackage(root, "demo", bytes.NewReader(raw), strings.ToUpper(digest))
		if err != nil || manifest.ID != "demo" {
			t.Fatalf("install: %v, %v", manifest, err)
		}
		found, invalid, err := Discover(root)
		if err != nil || len(invalid) != 0 || len(found) != 1 || found[0].ID != manifest.ID {
			t.Fatalf("discover: %v, %v, %v", found, invalid, err)
		}
	}
	install()
	if _, err := InstallPackage(root, "demo", bytes.NewReader(raw), digest); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("duplicate install: %v", err)
	}
	if err := RemovePackage(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if packages, err := os.ReadDir(root); err != nil || len(packages) != 1 || packages[0].Name() != ".package-lock" {
		t.Fatalf("remaining files: %v, %v", packages, err)
	}
	install()
	got, err := os.ReadFile(data) // #nosec G304 -- data is a fixture inside t.TempDir.
	if err != nil || string(got) != "keep" {
		t.Fatalf("retained data: %q, %v", got, err)
	}
}

func TestInstallPackageRejectsInvalidArchive(t *testing.T) {
	good := nativePackageEntries(t)
	for _, test := range []struct {
		name    string
		entries []packageEntry
		digest  string
		want    string
	}{
		{name: "checksum mismatch", entries: good, digest: strings.Repeat("0", 64), want: "checksum mismatch"},
		{name: "invalid checksum", entries: good, digest: "invalid", want: "64-digit"},
		{name: "wrong directory", entries: []packageEntry{{name: "other/manifest.json", data: good[0].data}}, want: "unexpected entry"},
		{name: "traversal", entries: append(append([]packageEntry{}, good...), packageEntry{name: "../escaped"}), want: "plugin ZIP"},
		{name: "duplicate", entries: append(append([]packageEntry{}, good...), good[0]), want: "duplicate entry"},
		{name: "symlink", entries: []packageEntry{good[0], {name: good[1].name, data: []byte("../outside"), mode: fs.ModeSymlink | 0o777}}, want: "invalid file"},
		{name: "manifest ID", entries: []packageEntry{{name: good[0].name, data: []byte(strings.Replace(installTestManifest, `"id":"demo"`, `"id":"other"`, 1))}, good[1]}, want: "matching directory ID"},
		{name: "protocol", entries: []packageEntry{{name: good[0].name, data: []byte(strings.Replace(installTestManifest, "version\":1", "version\":2", 1))}, good[1]}, want: "unsupported plugin protocol"},
		{name: "missing executable", entries: good[:1], want: "must contain"},
		{name: "wrong executable", entries: []packageEntry{good[0], {name: good[1].name, data: []byte("wrong platform")}}, want: "native executable for " + runtime.GOOS},
	} {
		t.Run(test.name, func(t *testing.T) {
			work := t.TempDir()
			root := filepath.Join(work, "plugins")
			raw, digest := makePackageZIP(t, test.entries)
			if test.digest != "" {
				digest = test.digest
			}
			if _, err := InstallPackage(root, "demo", bytes.NewReader(raw), digest); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("wanted error containing %q, got %v", test.want, err)
			}
			if files, err := os.ReadDir(root); !os.IsNotExist(err) && (err != nil || len(files) != 1 || files[0].Name() != ".package-lock") {
				t.Fatalf("failed installation left files: %v, %v", files, err)
			}
			if _, err := os.Stat(filepath.Join(work, "escaped")); !os.IsNotExist(err) {
				t.Fatalf("unexpected file outside staging: %v", err)
			}
		})
	}
}
