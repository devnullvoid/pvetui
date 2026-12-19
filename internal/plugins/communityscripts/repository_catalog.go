package communityscripts

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

const repositoryCatalogCacheKey = "communityscripts_github_catalog_v1"

var repositoryScriptPath = regexp.MustCompile(`^(ct|vm|tools/addon|tools/pve)/[a-zA-Z0-9][a-zA-Z0-9._-]*\.sh$`)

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
