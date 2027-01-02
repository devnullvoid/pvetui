package extensions

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEnsureEnabledInstallsMissingPlugin(t *testing.T) {
	t.Parallel()
	data, digest := makePackageZIP(t, nativePackageEntries(t))
	platform := runtime.GOOS + "-" + runtime.GOARCH
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		switch r.URL.Path {
		case "/index":
			_, _ = fmt.Fprint(w, registryFixture("https://"+r.Host, platform, digest))
		case "/asset":
			http.Redirect(w, r, "/release.zip", http.StatusFound)
		case "/release.zip":
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewRegistryClient(server.Client().Transport)
	root := filepath.Join(t.TempDir(), "plugins")

	installed, warnings := EnsureEnabled(t.Context(), root, AutoInstallOptions{
		Enabled: []string{"demo"}, RegistryURL: server.URL + "/index",
		HostVersion: "1.5.0", Platform: platform, Client: client,
	})
	if len(warnings) != 0 || len(installed) != 1 || installed[0].ID != "demo" {
		t.Fatalf("EnsureEnabled returned %+v, %v", installed, warnings)
	}
	if manifest, err := ReadManifest(filepath.Join(root, "demo")); err != nil || manifest.ID != "demo" {
		t.Fatalf("installed manifest = %+v, %v", manifest, err)
	}
	if _, err := os.Stat(filepath.Join(root, "demo", receiptName)); err != nil {
		t.Fatalf("missing registry receipt: %v", err)
	}
	before := requests
	installed, warnings = EnsureEnabled(t.Context(), root, AutoInstallOptions{
		Enabled: []string{"demo"}, RegistryURL: server.URL + "/index",
		HostVersion: "1.5.0", Platform: platform, Client: client,
	})
	if len(installed) != 0 || len(warnings) != 0 || requests != before {
		t.Fatalf("second EnsureEnabled accessed registry=%d: %+v, %v", requests-before, installed, warnings)
	}
}

func TestEnsureEnabledAllowsPrereleaseForPrereleaseHost(t *testing.T) {
	t.Parallel()
	data, digest := makePackageZIP(t, nativePackageEntries(t))
	platform := runtime.GOOS + "-" + runtime.GOARCH
	const version = "1.4.8-rc.1"
	index := fmt.Sprintf(`{"schema_version":1,"plugins":[{"id":"demo","name":"Demo","publisher":"Example",
		"repository":"https://github.com/example/demo",
		"releases":[{"version":%q,"min_pvetui":%q,"artifacts":{%q:{"url":"https://%s/release.zip","sha256":%q}}}]}]}`,
		version, version, platform, "PLACEHOLDER", digest)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index":
			// #nosec G705 -- Fixed test fixture served by the local TLS test server.
			_, _ = w.Write([]byte(strings.Replace(index, "https://PLACEHOLDER/", "https://"+r.Host+"/", 1)))
		case "/release.zip":
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewRegistryClient(server.Client().Transport)
	root := filepath.Join(t.TempDir(), "plugins")

	loaded, err := client.Load(t.Context(), server.URL+"/index")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loaded.Resolve("demo", "", version, platform); err == nil {
		t.Fatal("stable resolution unexpectedly selected a prerelease")
	}
	installed, warnings := EnsureEnabled(t.Context(), root, AutoInstallOptions{
		Enabled: []string{"demo"}, RegistryURL: server.URL + "/index",
		HostVersion: version, Platform: platform, Client: client,
	})
	if len(warnings) != 0 || len(installed) != 1 {
		t.Fatalf("EnsureEnabled prerelease returned %+v, %v", installed, warnings)
	}
}

func TestEnsureEnabledWarnsAndLeavesExistingPackage(t *testing.T) {
	t.Parallel()
	data, _ := makePackageZIP(t, nativePackageEntries(t))
	platform := runtime.GOOS + "-" + runtime.GOARCH
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index":
			_, _ = fmt.Fprint(w, registryFixture("https://"+r.Host, platform, strings.Repeat("0", 64)))
		case "/asset":
			http.Redirect(w, r, "/release.zip", http.StatusFound)
		case "/release.zip":
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewRegistryClient(server.Client().Transport)

	root := t.TempDir()
	pkg := filepath.Join(root, "demo")
	if err := os.Mkdir(pkg, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "manifest.json"), []byte(`{"protocol_version":1,"id":"demo","name":"Existing","actions":[{"id":"run","label":"Run","scope":"global"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	exe := "plugin"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(filepath.Join(pkg, exe), []byte("existing"), 0o700); err != nil { // #nosec G306 -- Test executable.
		t.Fatal(err)
	}
	installed, warnings := EnsureEnabled(t.Context(), root, AutoInstallOptions{
		Enabled: []string{"demo"}, RegistryURL: server.URL + "/index",
		HostVersion: "1.5.0", Platform: platform, Client: client,
	})
	if len(installed) != 0 || len(warnings) != 0 {
		t.Fatalf("existing package triggered install: %+v, %v", installed, warnings)
	}

	other := filepath.Join(t.TempDir(), "plugins")
	installed, warnings = EnsureEnabled(t.Context(), other, AutoInstallOptions{
		Enabled: []string{"demo"}, RegistryURL: server.URL + "/index",
		HostVersion: "1.5.0", Platform: platform, Client: client,
	})
	if len(installed) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0], "checksum mismatch") {
		t.Fatalf("bad checksum returned %+v, %v", installed, warnings)
	}
	if _, err := os.Stat(filepath.Join(other, "demo")); !os.IsNotExist(err) {
		t.Fatalf("bad checksum left package directory: %v", err)
	}
}

func TestResolveRegistryURLPrecedence(t *testing.T) {
	t.Setenv("PVETUI_PLUGIN_REGISTRY", "https://env.example.test/index.json")
	if got := ResolveRegistryURL("https://config.example.test/index.json"); got != "https://env.example.test/index.json" {
		t.Fatalf("environment did not take precedence: %q", got)
	}
	t.Setenv("PVETUI_PLUGIN_REGISTRY", "")
	if got := ResolveRegistryURL("https://config.example.test/index.json"); got != "https://config.example.test/index.json" {
		t.Fatalf("configured registry was not used: %q", got)
	}
	if got := ResolveRegistryURL(""); got != "https://raw.githubusercontent.com/devnullvoid/pvetui-plugin-registry/main/index.json" {
		t.Fatalf("official default = %q", got)
	}
}
