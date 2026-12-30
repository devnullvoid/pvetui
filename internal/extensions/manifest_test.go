package extensions

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReadManifest(t *testing.T) {
	const valid = `{"protocol_version":1,"id":"guest-insights","name":"Guest Insights","actions":[{"id":"list","label":"List guests","scope":"node"}]}`
	for _, tc := range []struct {
		name    string
		data    string
		wantErr bool
	}{
		{"valid", valid, false},
		{"wrong directory", strings.Replace(valid, "guest-insights", "another-plugin", 1), true},
		{"unsupported protocol", strings.Replace(valid, ":1", ":2", 1), true},
		{"unknown scope", strings.Replace(valid, "node", "storage", 1), true},
		{"trailing document", valid + "{}", true},
		{"oversize", valid + strings.Repeat(" ", maxManifestBytes), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "guest-insights")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadManifest(dir)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected manifest error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != "guest-insights" || len(got.Actions) != 1 || got.Actions[0].Scope != "node" {
				t.Fatalf("unexpected manifest: %+v", got)
			}
		})
	}
}

func TestDiscoverSkipsInvalidPackages(t *testing.T) {
	dir := t.TempDir()
	for id, content := range map[string]string{
		"guest-insights": `{"protocol_version":1,"id":"guest-insights","name":"Guest Insights","actions":[{"id":"list","label":"List","scope":"node"}]}`,
		"broken":         `{}`,
		"incomplete":     `{"protocol_version":1,"id":"incomplete","name":"Incomplete","actions":[{"id":"show","label":"Show","scope":"global"}]}`,
	} {
		pkg := filepath.Join(dir, id)
		if err := os.Mkdir(pkg, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkg, "manifest.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	executable := "plugin"
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, "guest-insights", executable), nil, 0o700); err != nil { // #nosec G306 -- Test executable.
		t.Fatal(err)
	}
	manifests, invalid, err := Discover(dir)
	if err != nil || len(invalid) != 2 || len(manifests) != 1 || manifests[0].ID != "guest-insights" {
		t.Fatalf("Discover returned %+v, %v, %v", manifests, invalid, err)
	}
	manifests, invalid, err = Discover(filepath.Join(dir, "absent"))
	if err != nil || len(invalid) != 0 || manifests == nil || len(manifests) != 0 {
		t.Fatalf("missing directory returned %+v, %v, %v", manifests, invalid, err)
	}
}
