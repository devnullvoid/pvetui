package extensions

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/blang/semver"
)

const maxRegistryBytes = 4 << 20

// RegistryClient fetches package metadata and artifacts over HTTPS.
type RegistryClient struct {
	client *http.Client
}

// NewRegistryClient creates a client. A nil transport uses the standard
// HTTP transport and the host's trusted certificate authorities.
func NewRegistryClient(transport http.RoundTripper) *RegistryClient {
	return &RegistryClient{client: &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many registry redirects")
			}
			return validateRegistryURL(req.URL)
		},
	}}
}

// RegistryIndex is a validated catalog of registry plugins and their releases.
type RegistryIndex struct {
	SchemaVersion int              `json:"schema_version"`
	Plugins       []RegistryPlugin `json:"plugins"`
	indexURL      string
}

// RegistryPlugin is a publisher's entry in a registry index.
type RegistryPlugin struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Description       string            `json:"description,omitempty"`
	Publisher         string            `json:"publisher"`
	Repository        string            `json:"repository"`
	ReleaseRepository string            `json:"release_repository,omitempty"`
	Releases          []RegistryRelease `json:"releases"`
}

// RegistryRelease specifies compatibility and assets for one released version.
type RegistryRelease struct {
	Version   *semver.Version          `json:"version"`
	MinPvetui *semver.Version          `json:"min_pvetui"`
	Before    *semver.Version          `json:"before_pvetui,omitempty"`
	Artifacts map[string]RegistryAsset `json:"artifacts"`
}

// RegistryAsset identifies an archive and its publisher-provided SHA-256 digest.
type RegistryAsset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// RegistrySelection is a compatible release and platform-specific archive.
type RegistrySelection struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Publisher   string        `json:"publisher"`
	Repository  string        `json:"repository"`
	Version     string        `json:"version"`
	MinPvetui   string        `json:"min_pvetui"`
	Before      string        `json:"before_pvetui,omitempty"`
	Platform    string        `json:"platform"`
	Asset       RegistryAsset `json:"asset"`
	indexURL    string
}

// Load fetches and validates a registry's versioned JSON index.
func (r *RegistryClient) Load(ctx context.Context, indexURL string) (RegistryIndex, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := r.get(ctx, indexURL)
	if err != nil {
		return RegistryIndex{}, fmt.Errorf("fetch plugin registry: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	index, err := readRegistryIndex(res.Body)
	if err != nil {
		return RegistryIndex{}, err
	}
	index.indexURL = indexURL
	return index, nil
}

// Install downloads the selected archive and hands its verified contents to the
// same package installer used for local archives.
func (r *RegistryClient) Install(ctx context.Context, root string, selected RegistrySelection) (Manifest, error) {
	return r.changePackage(ctx, root, selected, false)
}

// Update installs a newer verified release from the original registry and
// repository, preserving the prior package if validation or activation fails.
func (r *RegistryClient) Update(ctx context.Context, root string, selected RegistrySelection) (Manifest, error) {
	return r.changePackage(ctx, root, selected, true)
}

func (r *RegistryClient) changePackage(ctx context.Context, root string, selected RegistrySelection, update bool) (Manifest, error) {
	if selected.indexURL == "" {
		return Manifest{}, fmt.Errorf("package release must come from a loaded registry")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := r.get(ctx, selected.Asset.URL)
	if err != nil {
		return Manifest{}, fmt.Errorf("download plugin %q: %w", selected.ID, err)
	}
	defer func() { _ = res.Body.Close() }()
	receipt := packageReceipt{Version: selected.Version, Index: selected.indexURL, Repository: selected.Repository}
	return installPackage(root, selected.ID, res.Body, selected.Asset.SHA256, &receipt, update)
}

func (r *RegistryClient) get(ctx context.Context, rawURL string) (*http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid registry URL")
	}
	if err := validateRegistryURL(u); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create registry request: %w", err)
	}
	res, err := r.client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, fmt.Errorf("send registry request: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("registry HTTP status %d", res.StatusCode)
	}
	return res, nil
}

func validateRegistryURL(u *url.URL) error {
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("registry URLs must use HTTPS without credentials or fragments")
	}
	return nil
}

func readRegistryIndex(reader io.Reader) (RegistryIndex, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxRegistryBytes+1))
	if err != nil {
		return RegistryIndex{}, fmt.Errorf("read plugin registry: %w", err)
	}
	if len(data) > maxRegistryBytes {
		return RegistryIndex{}, fmt.Errorf("plugin registry exceeds %d bytes", maxRegistryBytes)
	}
	return decodeRegistry(data)
}

func decodeRegistry(data []byte) (RegistryIndex, error) {
	var index RegistryIndex
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&index); err != nil {
		return RegistryIndex{}, fmt.Errorf("decode plugin registry: %w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF {
		return RegistryIndex{}, fmt.Errorf("unexpected data after plugin registry")
	}
	if index.SchemaVersion != 1 || index.Plugins == nil {
		return RegistryIndex{}, fmt.Errorf("expected plugin registry schema_version 1 and a plugins array")
	}
	seen := make(map[string]bool, len(index.Plugins))
	for _, plugin := range index.Plugins {
		if seen[plugin.ID] {
			return RegistryIndex{}, fmt.Errorf("duplicate registry plugin %q", plugin.ID)
		}
		seen[plugin.ID] = true
		if err := validateRegistryPlugin(plugin); err != nil {
			return RegistryIndex{}, fmt.Errorf("registry plugin %q: %w", plugin.ID, err)
		}
	}
	return index, nil
}

func validateRegistryPlugin(plugin RegistryPlugin) error {
	if !identifier.MatchString(plugin.ID) || strings.TrimSpace(plugin.Name) == "" || strings.TrimSpace(plugin.Publisher) == "" {
		return fmt.Errorf("requires a valid ID, name and publisher")
	}
	if repo, err := url.Parse(plugin.Repository); err != nil || validateRegistryURL(repo) != nil {
		return fmt.Errorf("invalid source repository URL")
	}
	if plugin.ReleaseRepository != "" {
		if repo, err := url.Parse(plugin.ReleaseRepository); err != nil || validateRegistryURL(repo) != nil {
			return fmt.Errorf("invalid release repository URL")
		}
	}
	if len(plugin.Releases) == 0 {
		return fmt.Errorf("requires at least one release")
	}
	seen := make(map[string]bool, len(plugin.Releases))
	for _, release := range plugin.Releases {
		if release.Version == nil || release.MinPvetui == nil || len(release.Artifacts) == 0 ||
			(release.Before != nil && !release.MinPvetui.LT(*release.Before)) {
			return fmt.Errorf("release requires a version, valid pvetui bounds and artifacts")
		}
		precedence := *release.Version
		precedence.Build = nil
		key := precedence.String()
		if seen[key] {
			return fmt.Errorf("duplicate release version %q", key)
		}
		seen[key] = true
		for platform, asset := range release.Artifacts {
			if !identifier.MatchString(platform) || !strings.Contains(platform, "-") {
				return fmt.Errorf("invalid artifact platform %q", platform)
			}
			if artifact, err := url.Parse(asset.URL); err != nil || validateRegistryURL(artifact) != nil {
				return fmt.Errorf("invalid artifact URL for %q", platform)
			}
			if digest, err := hex.DecodeString(asset.SHA256); err != nil || len(digest) != 32 {
				return fmt.Errorf("invalid artifact SHA-256 for %q", platform)
			}
		}
	}
	return nil
}

// Search returns the latest compatible stable release for each matching plugin.
func (i RegistryIndex) Search(query, hostVersion, platform string) ([]RegistrySelection, error) {
	host, err := registryHostVersion(hostVersion)
	if err != nil {
		return nil, err
	}
	results := make([]RegistrySelection, 0)
	query = strings.ToLower(strings.TrimSpace(query))
	for _, plugin := range i.Plugins {
		text := strings.Join([]string{plugin.ID, plugin.Name, plugin.Description, plugin.Publisher}, " ")
		if strings.Contains(strings.ToLower(text), query) {
			if selected, ok := plugin.selectRelease("", host, platform, false); ok {
				selected.indexURL = i.indexURL
				results = append(results, selected)
			}
		}
	}
	slices.SortFunc(results, func(a, b RegistrySelection) int { return cmp.Compare(a.ID, b.ID) })
	return results, nil
}

// Resolve selects the requested compatible version, or the latest compatible
// stable release when requestedVersion is empty.
func (i RegistryIndex) Resolve(id, requestedVersion, hostVersion, platform string) (RegistrySelection, error) {
	host, err := registryHostVersion(hostVersion)
	if err != nil {
		return RegistrySelection{}, err
	}
	if requestedVersion != "" {
		requestedVersion = strings.TrimPrefix(requestedVersion, "v")
		if _, err := semver.Parse(requestedVersion); err != nil {
			return RegistrySelection{}, fmt.Errorf("requested plugin version must be a semantic version")
		}
	}
	for _, plugin := range i.Plugins {
		if plugin.ID != id {
			continue
		}
		selected, ok := plugin.selectRelease(requestedVersion, host, platform, false)
		if !ok {
			return RegistrySelection{}, fmt.Errorf("plugin %q has no matching release for pvetui %s on %s", id, host, platform)
		}
		selected.indexURL = i.indexURL
		return selected, nil
	}
	return RegistrySelection{}, fmt.Errorf("plugin %q is absent from the registry", id)
}

// resolveAuto selects a stable compatible release for automatic installation,
// falling back to a compatible prerelease for prerelease host versions.
func (i RegistryIndex) resolveAuto(id, hostVersion, platform string) (RegistrySelection, error) {
	host, err := registryHostVersion(hostVersion)
	if err != nil {
		return RegistrySelection{}, err
	}
	for _, plugin := range i.Plugins {
		if plugin.ID != id {
			continue
		}
		selected, ok := plugin.selectRelease("", host, platform, false)
		if !ok && len(host.Pre) != 0 {
			selected, ok = plugin.selectRelease("", host, platform, true)
		}
		if !ok {
			return RegistrySelection{}, fmt.Errorf("plugin %q has no matching release for pvetui %s on %s", id, host, platform)
		}
		selected.indexURL = i.indexURL
		return selected, nil
	}
	return RegistrySelection{}, fmt.Errorf("plugin %q is absent from the registry", id)
}

func registryHostVersion(version string) (semver.Version, error) {
	host, err := semver.Parse(strings.TrimPrefix(version, "v"))
	if err != nil {
		return semver.Version{}, fmt.Errorf("registry compatibility requires a semantic pvetui version (running %q)", version)
	}
	return host, nil
}

func (p RegistryPlugin) selectRelease(requested string, host semver.Version, platform string, allowPrerelease bool) (RegistrySelection, bool) {
	var best *RegistryRelease
	for idx := range p.Releases {
		release := &p.Releases[idx]
		if _, exists := release.Artifacts[platform]; !exists || host.LT(*release.MinPvetui) || (release.Before != nil && !host.LT(*release.Before)) {
			continue
		}
		if requested != "" {
			if release.Version.String() != requested {
				continue
			}
		} else if len(release.Version.Pre) != 0 && !allowPrerelease {
			continue
		}
		if best == nil || best.Version.LT(*release.Version) {
			best = release
		}
	}
	if best == nil {
		return RegistrySelection{}, false
	}
	selected := RegistrySelection{
		ID: p.ID, Name: p.Name, Description: p.Description, Publisher: p.Publisher, Repository: p.Repository,
		Version: best.Version.String(), MinPvetui: best.MinPvetui.String(), Platform: platform, Asset: best.Artifacts[platform],
	}
	if best.Before != nil {
		selected.Before = best.Before.String()
	}
	return selected, true
}
