package extensions

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	githubPathPart  = regexp.MustCompile(`^[A-Za-z0-9_.+-]+$`)
	windowsDeviceID = regexp.MustCompile(`^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)
)

// CheckRegistry verifies a proposed GitHub-hosted registry index and its
// archives without installing or launching a plugin. If assetsDir is set,
// read each archive from ID/VERSION/PLATFORM.zip under that directory.
func CheckRegistry(ctx context.Context, index io.Reader, assetsDir string) (int, error) {
	if assetsDir == "" {
		client := NewRegistryClient(nil)
		client.client.CheckRedirect = checkReleaseAssetRedirect
		return checkRegistry(ctx, index, func(ctx context.Context, _, _, _ string, address string) (io.ReadCloser, error) {
			res, err := client.get(ctx, address)
			if err != nil {
				return nil, err
			}
			return res.Body, nil
		})
	}

	root, err := os.OpenRoot(assetsDir)
	if err != nil {
		return 0, fmt.Errorf("open local release assets: %w", err)
	}
	defer func() { _ = root.Close() }()
	return checkRegistry(ctx, index, func(_ context.Context, id, version, platform, _ string) (io.ReadCloser, error) {
		return root.Open(filepath.Join(id, version, platform+".zip"))
	})
}

type openReleaseAsset func(ctx context.Context, id, version, platform, address string) (io.ReadCloser, error)

func checkRegistry(ctx context.Context, reader io.Reader, open openReleaseAsset) (int, error) {
	index, err := readRegistryIndex(reader)
	if err != nil {
		return 0, err
	}
	checked := 0
	for _, plugin := range index.Plugins {
		for _, release := range plugin.Releases {
			for _, platform := range slices.Sorted(maps.Keys(release.Artifacts)) {
				asset := release.Artifacts[platform]
				if err := checkReleaseAsset(ctx, plugin, release.Version.String(), platform, asset, open); err != nil {
					return checked, fmt.Errorf("%s %s %s: %w", plugin.ID, release.Version, platform, err)
				}
				checked++
			}
		}
	}
	return checked, nil
}

func checkReleaseAsset(ctx context.Context, plugin RegistryPlugin, version, platform string, asset RegistryAsset, open openReleaseAsset) error {
	if err := validateGitHubReleaseAsset(plugin.Repository, plugin.ReleaseRepository, asset.URL); err != nil {
		return err
	}
	if !filepath.IsLocal(plugin.ID) {
		return fmt.Errorf("plugin ID is invalid on this system")
	}
	goos, goarch, _ := strings.Cut(platform, "-")
	if goos == "windows" && windowsDeviceID.MatchString(plugin.ID) {
		return fmt.Errorf("plugin ID is a reserved Windows device name")
	}
	switch platform {
	case "linux-386", "linux-amd64", "linux-arm", "linux-arm64", "darwin-amd64", "darwin-arm64",
		"windows-386", "windows-amd64", "windows-arm64":
	default:
		return fmt.Errorf("unsupported release platform %q", platform)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	archive, err := open(ctx, plugin.ID, version, platform, asset.URL)
	if err != nil {
		return fmt.Errorf("open release archive: %w", err)
	}
	defer func() { _ = archive.Close() }()

	stage, err := os.MkdirTemp("", "pvetui-registry-check-")
	if err != nil {
		return fmt.Errorf("stage release archive: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	_, err = stagePackage(stage, plugin.ID, archive, asset.SHA256, goos, goarch)
	return err
}

func validateGitHubReleaseAsset(repositoryURL, releaseRepositoryURL, assetURL string) error {
	repoParts, err := parseGitHubRepository(repositoryURL)
	if err != nil {
		return fmt.Errorf("invalid source repository URL")
	}
	assetParts := repoParts
	if releaseRepositoryURL != "" {
		releaseParts, err := parseGitHubRepository(releaseRepositoryURL)
		if err != nil {
			return fmt.Errorf("invalid release repository URL")
		}
		if !strings.EqualFold(releaseParts[0], repoParts[0]) {
			return fmt.Errorf("release repository must have the same GitHub owner as the source repository")
		}
		assetParts = releaseParts
	}
	asset, err := url.Parse(assetURL)
	if err != nil || validateRegistryURL(asset) != nil {
		return fmt.Errorf("invalid release archive URL")
	}
	parts := strings.Split(strings.TrimPrefix(asset.EscapedPath(), "/"), "/")
	if !strings.EqualFold(asset.Host, "github.com") || asset.RawQuery != "" || asset.ForceQuery ||
		len(parts) != 6 || !strings.EqualFold(parts[0], assetParts[0]) || !strings.EqualFold(parts[1], assetParts[1]) ||
		parts[2] != "releases" || parts[3] != "download" ||
		!validReleaseTag(parts[4]) || !validGitHubPathPart(parts[5]) || !strings.HasSuffix(parts[5], ".zip") {
		if releaseRepositoryURL == "" {
			return fmt.Errorf("archive URL must point to a release ZIP in the source repository")
		}
		return fmt.Errorf("archive URL must point to a release ZIP in the declared release repository")
	}
	return nil
}

func parseGitHubRepository(rawURL string) ([]string, error) {
	repo, err := url.Parse(rawURL)
	if err != nil || validateRegistryURL(repo) != nil {
		return nil, fmt.Errorf("invalid repository URL")
	}
	parts := strings.Split(strings.TrimPrefix(strings.TrimSuffix(repo.Path, "/"), "/"), "/")
	if !strings.EqualFold(repo.Host, "github.com") || !repoFieldsValid(parts) || repo.RawQuery != "" || repo.ForceQuery {
		return nil, fmt.Errorf("repository must be a public github.com owner/repository URL")
	}
	return parts, nil
}

func repoFieldsValid(parts []string) bool {
	return len(parts) == 2 && validGitHubPathPart(parts[0]) && validGitHubPathPart(parts[1])
}

func validGitHubPathPart(part string) bool {
	return part != "." && part != ".." && githubPathPart.MatchString(part)
}

func validReleaseTag(escaped string) bool {
	tag, err := url.PathUnescape(escaped)
	if err != nil {
		return false
	}
	for _, part := range strings.Split(tag, "/") {
		if !validGitHubPathPart(part) {
			return false
		}
	}
	return true
}

func checkReleaseAssetRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("too many release archive redirects")
	}
	if err := validateRegistryURL(req.URL); err != nil {
		return err
	}
	switch strings.ToLower(req.URL.Host) {
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return nil
	default:
		return fmt.Errorf("release archive redirected outside GitHub's asset storage")
	}
}
