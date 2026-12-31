package communityscripts

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

const repositoryCatalogCacheKey = "communityscripts_github_catalog_v1"
const publicIndexURL = "https://community-scripts.org/api/scripts-index"

var repositoryScriptPath = regexp.MustCompile(`^(ct|vm|tools/addon|tools/pve)/[a-zA-Z0-9][a-zA-Z0-9._-]*\.sh$`)

func fetchPublicIndex(fetch func(string, any) error) ([]Script, error) {
	var response struct {
		Scripts []struct {
			Slug   string `json:"slug"`
			Name   string `json:"name"`
			Type   string `json:"type"`
			Status string `json:"status"`
		} `json:"scripts"`
	}
	if err := fetch(publicIndexURL, &response); err != nil {
		return nil, err
	}
	var scripts []Script
	for _, item := range response.Scripts {
		p := buildScriptPath(item.Type, item.Slug)
		if item.Name == "" || (!repositoryScriptPath.MatchString(p) && !(item.Type == "turnkey" && item.Slug == "turnkey")) {
			continue
		}
		scripts = append(scripts, NormalizeScript(Script{
			Name: item.Name, Slug: item.Slug, SourceType: item.Type, ScriptPath: p,
			IsDisabled: item.Status != "active" && item.Status != "deleted",
			IsDeleted:  item.Status == "deleted",
		}))
	}
	if len(scripts) == 0 {
		return nil, fmt.Errorf("no usable scripts in the public index")
	}
	return scripts, nil
}

// ParseRepositoryScript accepts only explicit entrypoint paths in the upstream repositories.
func ParseRepositoryScript(ref string) (Script, error) {
	p, dev := strings.CutPrefix(strings.TrimSpace(ref), "dev:")
	if !strings.HasSuffix(p, ".sh") {
		p += ".sh"
	}
	if !repositoryScriptPath.MatchString(p) && (dev || p != "turnkey/turnkey.sh") {
		return Script{}, fmt.Errorf("invalid script path %q: use ct/, vm/, tools/addon/, or tools/pve/, with dev: for development scripts", ref)
	}
	slug := strings.TrimSuffix(path.Base(p), ".sh")
	return NormalizeScript(Script{Name: slug, Slug: slug, ScriptPath: p, IsDev: dev}), nil
}

// VerifyScriptURL checks file availability, not upstream install status.
func VerifyScriptURL(script Script) error {
	ok, err := ScriptURLExists(script)
	if err != nil {
		return fmt.Errorf("failed to verify script URL: %w", err)
	}
	if !ok {
		return fmt.Errorf("script URL not found: %s", RawScriptURL(script))
	}
	return nil
}

func fetchRepositoryCatalog(fetch func(string, any) error) ([]Script, error) {
	var response struct {
		Truncated bool `json:"truncated"`
		Tree      []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Mode string `json:"mode"`
		} `json:"tree"`
	}
	if err := fetch(GitHubAPIRepo+"/git/trees/main?recursive=1", &response); err != nil {
		return nil, err
	}
	if response.Truncated {
		return nil, fmt.Errorf("GitHub returned a truncated repository tree")
	}

	var scripts []Script
	for _, entry := range response.Tree {
		if entry.Type != "blob" || (entry.Mode != "100644" && entry.Mode != "100755") || !repositoryScriptPath.MatchString(entry.Path) {
			continue
		}
		slug := strings.TrimSuffix(path.Base(entry.Path), ".sh")
		scripts = append(scripts, NormalizeScript(Script{
			Name: slug, Slug: slug, ScriptPath: entry.Path, DiscoveryOnly: true,
		}))
	}
	if len(scripts) == 0 {
		return nil, fmt.Errorf("no script entrypoints found in the GitHub repository tree")
	}
	sort.Slice(scripts, func(i, j int) bool { return scripts[i].ScriptPath < scripts[j].ScriptPath })
	return scripts, nil
}
