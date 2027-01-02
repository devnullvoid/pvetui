package extensions

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testGitHubRelease = "https://github.com/example/demo/releases/download/v1/demo.zip"

func fixtureReleaseIndexFor(repository, releaseRepository, platform, assetURL, digest string) string {
	release := ""
	if releaseRepository != "" {
		release = fmt.Sprintf(`,"release_repository":%q`, releaseRepository)
	}
	return fmt.Sprintf(`{"schema_version":1,"plugins":[{
		"id":"demo","name":"Demo","publisher":"Example","repository":%q%s,
		"releases":[{"version":"1.0.0","min_pvetui":"1.0.0","artifacts":{%q:{"url":%q,"sha256":%q}}}]
	}]}`, repository, release, platform, assetURL, digest)
}

func TestCheckRegistryLocalArchives(t *testing.T) {
	t.Parallel()
	platform := runtime.GOOS + "-" + runtime.GOARCH
	entries := nativePackageEntries(t)
	goodZIP, digest := makePackageZIP(t, entries)
	splitRepo := "https://github.com/example/demo-plugins"
	splitAsset := "https://github.com/example/demo-plugins/releases/download/plugins-v1/demo.zip"
	for _, tc := range []struct {
		name, platform, repository, releaseRepository, url, digest string
		archive                                                    []byte
		want                                                       string
	}{
		{"compatible ZIP", platform, "", "", testGitHubRelease, digest, goodZIP, ""},
		{"monorepo tag", platform, "", "", strings.Replace(testGitHubRelease, "/download/v1/", "/download/demo%2Fv1/", 1), digest, goodZIP, ""},
		{"separate same-owner release repository", platform, "", splitRepo, splitAsset, digest, goodZIP, ""},
		{"release repository different owner", platform, "", "https://github.com/other/demo-plugins", splitAsset, digest, goodZIP, "same GitHub owner"},
		{"release archive outside release repository", platform, "", splitRepo, testGitHubRelease, digest, goodZIP, "declared release repository"},
		{"invalid release repository", platform, "", "http://github.com/example/demo-plugins", splitAsset, digest, goodZIP, "invalid release repository URL"},
		{"missing ZIP", platform, "", "", testGitHubRelease, digest, nil, "open release archive"},
		{"wrong repository", platform, "", "", strings.Replace(testGitHubRelease, "/example/demo/", "/another/demo/", 1), digest, goodZIP, "source repository"},
		{"wrong checksum", platform, "", "", testGitHubRelease, strings.Repeat("0", 64), goodZIP, "checksum mismatch"},
		{"unsupported platform", "openbsd-amd64", "", "", testGitHubRelease, digest, goodZIP, "unsupported release platform"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			staged := t.TempDir()
			if tc.archive != nil {
				folder := filepath.Join(staged, "demo", "1.0.0")
				if err := os.MkdirAll(folder, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(folder, tc.platform+".zip"), tc.archive, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			repository := tc.repository
			if repository == "" {
				repository = "https://github.com/example/demo"
			}
			index := fixtureReleaseIndexFor(repository, tc.releaseRepository, tc.platform, tc.url, tc.digest)
			count, err := CheckRegistry(t.Context(), strings.NewReader(index), staged)
			if tc.want == "" {
				if err != nil || count != 1 {
					t.Fatalf("CheckRegistry = %d, %v", count, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) || count != 0 {
				t.Fatalf("CheckRegistry = %d, %v; want %q", count, err, tc.want)
			}
		})
	}
}

func TestCheckReleaseAssetRedirect(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		url   string
		allow bool
	}{
		{"https://release-assets.githubusercontent.com/github-production-release-asset?signature=example", true},
		{"https://objects.githubusercontent.com/github-production-release-asset", true},
		{"http://objects.githubusercontent.com/github-production-release-asset", false},
		{"https://objects.githubusercontent.com:8443/asset", false},
		{"https://objects.githubusercontent.com.example.test/asset", false},
		{"https://github.com/other/repo/releases/download/v1/example.zip", false},
		{"https://127.0.0.1/asset", false},
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, tc.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkReleaseAssetRedirect(req, nil); (err == nil) != tc.allow {
			t.Errorf("redirect to %s: %v", tc.url, err)
		}
	}
}
