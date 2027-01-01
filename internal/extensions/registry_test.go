package extensions

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func registryFixture(baseURL, platform, checksum string) string {
	release := func(version, minimum, maximum, target string) string {
		bound := ""
		if maximum != "" {
			bound = fmt.Sprintf(`,"before_pvetui":%q`, maximum)
		}
		return fmt.Sprintf(`{"version":%q,"min_pvetui":%q%s,"artifacts":{%q:{"url":%q,"sha256":%q}}}`,
			version, minimum, bound, target, baseURL+"/asset", checksum)
	}
	return fmt.Sprintf(`{"schema_version":1,"plugins":[{"id":"demo","name":"Demo","description":"inventory tool",
		"publisher":"Example","repository":"https://github.com/example/demo","releases":[%s]}]}`,
		strings.Join([]string{
			release("1.9.0", "1.0.0", "", platform),
			release("1.10.0", "1.0.0", "2.0.0", platform),
			release("1.11.0", "1.0.0", "", "other-arch"),
			release("1.12.0", "2.0.0", "", platform),
			release("2.0.0-rc.1", "1.0.0", "", platform),
		}, ","))
}

func TestRegistryResolveAndInstall(t *testing.T) {
	t.Parallel()
	data, digest := makePackageZIP(t, nativePackageEntries(t))
	platform := runtime.GOOS + "-" + runtime.GOARCH
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index":
			_, _ = fmt.Fprint(w, registryFixture("https://"+r.Host, platform, digest))
		case "/asset":
			http.Redirect(w, r, "/release.zip", http.StatusFound)
		case "/release.zip":
			_, _ = w.Write(data)
		case "/insecure":
			http.Redirect(w, r, "http://127.0.0.1:1/index", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewRegistryClient(server.Client().Transport)
	index, err := client.Load(t.Context(), server.URL+"/index")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Load(t.Context(), server.URL+"/insecure"); err == nil || !strings.Contains(err.Error(), "must use HTTPS") {
		t.Fatalf("redirect to HTTP = %v", err)
	}
	matches, err := index.Search("INVENTORY", "v1.5.0", platform)
	if err != nil || len(matches) != 1 || matches[0].Version != "1.10.0" || matches[0].Before != "2.0.0" {
		t.Fatalf("search returned %v, %v", matches, err)
	}
	matches, err = index.Search("absent", "1.5.0", platform)
	if err != nil || len(matches) != 0 {
		t.Fatalf("nonmatching search returned %v, %v", matches, err)
	}

	for _, test := range []struct{ host, requested, platform, want string }{
		{"1.9.0", "", platform, "1.10.0"},
		{"2.0.0", "", platform, "1.12.0"},
		{"2.0.0", "1.10.0", platform, ""},
		{"1.0.0", "v2.0.0-rc.1", platform, "2.0.0-rc.1"},
		{"0.9.0", "", platform, ""},
		{"1.9.0", "", "absent-platform", ""},
		{"dev", "", platform, ""},
		{"1.9.0", "v", platform, ""},
	} {
		selected, err := index.Resolve("demo", test.requested, test.host, test.platform)
		if (err == nil) != (test.want != "") || selected.Version != test.want {
			t.Errorf("resolve %+v = %q, %v", test, selected.Version, err)
		}
	}

	selected, err := index.Resolve("demo", "", "1.5.0", platform)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "plugins")
	untrusted := selected
	untrusted.Asset.SHA256 = strings.Repeat("0", 64)
	if _, err := client.Install(t.Context(), root, untrusted); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("bad digest = %v", err)
	}
	manifest, err := client.Install(t.Context(), root, selected)
	if err != nil || manifest.ID != "demo" {
		t.Fatalf("install returned %v, %v", manifest, err)
	}
}

func TestRegistryRejectsInvalidIndex(t *testing.T) {
	t.Parallel()
	good := registryFixture("https://example.test", "linux-amd64", strings.Repeat("a", 64))
	for _, test := range []struct{ old, replacement, want string }{
		{`"schema_version":1`, `"schema_version":2`, "schema_version"},
		{`"publisher":"Example"`, `"publisher":" "`, "publisher"},
		{`"version":"1.9.0"`, `"version":"1.10.0+metadata"`, "duplicate release version"},
		{`"before_pvetui":"2.0.0"`, `"before_pvetui":"1.0.0"`, "bounds"},
		{`https://example.test/asset`, `https://user:pass@example.test/asset`, "invalid artifact URL"},
		{`"repository":"https://github.com/example/demo"`, `"repository":"https://github.com/example/demo","release_repository":"http://example.test/releases"`, "invalid release repository URL"},
		{strings.Repeat("a", 64), "sha256", "invalid artifact SHA-256"},
	} {
		raw := strings.Replace(good, test.old, test.replacement, 1)
		if _, err := decodeRegistry([]byte(raw)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("changed %q: want %q, got %v", test.old, test.want, err)
		}
	}
}

func TestRegistrySplitReleaseRepositoryKeepsSourceOrigin(t *testing.T) {
	t.Parallel()
	raw := `{"schema_version":1,"plugins":[{"id":"demo","name":"Demo","publisher":"Example",
		"repository":"https://github.com/example/pvetui",
		"release_repository":"https://github.com/example/pvetui-plugins",
		"releases":[{"version":"1.0.0","min_pvetui":"1.0.0","artifacts":{"linux-amd64":{"url":"https://github.com/example/pvetui-plugins/releases/download/plugins-v1/demo.zip","sha256":"` + strings.Repeat("a", 64) + `"}}}]}]}`
	index, err := decodeRegistry([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	selected, err := index.Resolve("demo", "", "1.5.0", "linux-amd64")
	if err != nil {
		t.Fatal(err)
	}
	if selected.Repository != "https://github.com/example/pvetui" {
		t.Fatalf("selection origin = %q, want source repository", selected.Repository)
	}
}
