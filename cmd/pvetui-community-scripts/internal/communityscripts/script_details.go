package communityscripts

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/cache"
)

const publicDetailURL = "https://community-scripts.org/api/script-detail"

// EnrichScriptDetails adds display metadata without changing the installer.
func EnrichScriptDetails(script Script) Script {
	return enrichScriptDetails(script, getPluginCache(), fetchMetadata)
}

type publicScriptDetail struct {
	Script struct {
		Slug          string `json:"slug"`
		Name          string `json:"name"`
		IsDisabled    bool   `json:"is_disabled"`
		IsDeleted     bool   `json:"is_deleted"`
		Description   string `json:"description"`
		Documentation string `json:"documentation"`
		Website       string `json:"website"`
		Port          int    `json:"port"`
		Created       string `json:"script_created"`
		IsDev         bool   `json:"is_dev"`
		Expand        struct {
			Type struct {
				Type string `json:"type"`
			} `json:"type"`
			Categories []struct {
				Name string `json:"name"`
			} `json:"categories"`
		} `json:"expand"`
		InstallMethods []struct {
			Script     string `json:"script"`
			ConfigPath string `json:"config_path"`
		} `json:"install_methods"`
	} `json:"script"`
}

func enrichScriptDetails(script Script, c cache.Cache, fetch func(string, any) error) Script {
	if script.Slug == "" {
		return script
	}
	detail, err := loadScriptDetail(script.Slug, c, fetch)
	if err != nil {
		getScriptsLogger().Debug("Public script details unavailable: %v", err)
		return script
	}
	if detail.Script.Expand.Type.Type != script.SourceType || detail.Script.IsDev != script.IsDev {
		return script
	}
	return detail.enrich(script)
}

// LookupScriptDetails resolves an exact slug for display, including unlisted development scripts.
func LookupScriptDetails(ref string) (Script, error) {
	return lookupScriptDetails(ref, getPluginCache(), fetchMetadata)
}

func lookupScriptDetails(ref string, c cache.Cache, fetch func(string, any) error) (Script, error) {
	slug, dev := strings.CutPrefix(strings.ToLower(strings.TrimSpace(ref)), "dev:")
	if !repositoryScriptPath.MatchString("ct/" + slug + ".sh") {
		return Script{}, fmt.Errorf("expected an exact script slug, optionally prefixed with dev: for development scripts")
	}
	detail, err := loadScriptDetail(slug, c, fetch)
	if err != nil {
		return Script{}, err
	}
	record := detail.Script
	if dev && !record.IsDev {
		return Script{}, fmt.Errorf("script %q is not a development script", slug)
	}
	kind := record.Expand.Type.Type
	p := buildScriptPath(kind, slug)
	if !repositoryScriptPath.MatchString(p) && !(kind == "turnkey" && slug == "turnkey") {
		return Script{}, fmt.Errorf("unsupported script type %q", kind)
	}
	return detail.enrich(NormalizeScript(Script{
		Name: record.Name, Slug: slug, SourceType: kind, ScriptPath: p,
		IsDev: record.IsDev, IsDisabled: record.IsDisabled, IsDeleted: record.IsDeleted,
	})), nil
}

func loadScriptDetail(slug string, c cache.Cache, fetch func(string, any) error) (publicScriptDetail, error) {
	var detail publicScriptDetail
	escapedSlug := url.QueryEscape(slug)
	key := "public_script_detail_v1:" + escapedSlug
	if cached, err := c.Get(key, &detail); err == nil && cached && detail.Script.Slug == slug && detail.Script.Name != "" {
		return detail, nil
	}
	detail = publicScriptDetail{}
	if err := fetch(publicDetailURL+"?slug="+escapedSlug, &detail); err != nil {
		return publicScriptDetail{}, err
	}
	if detail.Script.Slug != slug || detail.Script.Name == "" {
		return publicScriptDetail{}, fmt.Errorf("no matching details for script %q", slug)
	}
	if err := c.Set(key, detail, 24*time.Hour); err != nil {
		getScriptsLogger().Debug("Failed to cache public script details: %v", err)
	}
	return detail, nil
}

func (response publicScriptDetail) enrich(script Script) Script {
	detail := response.Script
	script.Description = cleanDescription(detail.Description)
	script.Documentation = detail.Documentation
	script.Website = detail.Website
	script.InterfacePort = detail.Port
	script.DateCreated = detail.Created
	script.Categories = nil
	for _, category := range detail.Expand.Categories {
		if category.Name != "" {
			script.Categories = append(script.Categories, category.Name)
		}
	}
	for _, method := range detail.InstallMethods {
		if method.Script == script.ScriptPath && method.ConfigPath != "" {
			script.ConfigPath = method.ConfigPath
			break
		}
	}
	return script
}
