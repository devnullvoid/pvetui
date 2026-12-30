package communityscripts

import (
	"fmt"
	"slices"
	"strings"
)

func findCatalogScript(nameOrSlug string) (Script, error) {
	scripts, err := FetchScripts()
	if err != nil {
		return Script{}, fmt.Errorf("failed to fetch community scripts: %w", err)
	}

	return FindScript(scripts, nameOrSlug)
}

// ValidateCatalogInstall checks whether a catalog entry can be installed.
func ValidateCatalogInstall(script Script) error {
	switch {
	case script.DiscoveryOnly:
		return fmt.Errorf("cannot install %q: GitHub fallback entries are discovery-only", script.ScriptPath)
	case script.ScriptPath == "":
		return fmt.Errorf("script %q does not have a supported install script path", script.Slug)
	case script.IsDisabled:
		return fmt.Errorf("script %q is disabled upstream", script.Slug)
	case script.IsDeleted:
		return fmt.Errorf("script %q is deleted upstream", script.Slug)
	default:
		return nil
	}
}

// IsScriptPath reports whether ref is an explicit installer path.
func IsScriptPath(ref string) bool {
	return strings.Contains(ref, "/") || strings.HasPrefix(ref, "dev:")
}

// ResolveCatalogInstall resolves and optionally verifies an installer reference.
func ResolveCatalogInstall(ref string, skipURLCheck bool) (Script, error) {
	var script Script
	var err error
	if IsScriptPath(ref) {
		if skipURLCheck {
			return Script{}, fmt.Errorf("explicit script paths require URL verification")
		}
		script, err = ParseRepositoryScript(ref)
	} else {
		script, err = findCatalogScript(ref)
	}
	if err != nil {
		return Script{}, err
	}
	if err := ValidateCatalogInstall(script); err != nil {
		return Script{}, err
	}
	if !skipURLCheck {
		if err := VerifyScriptURL(script); err != nil {
			return Script{}, err
		}
	}
	return script, nil
}

// InspectCatalogScript looks up the catalog or exact development slug and enriches details.
func InspectCatalogScript(reference string) (Script, error) {
	var err error
	ref := strings.TrimSpace(reference)
	var script Script
	if strings.HasPrefix(strings.ToLower(ref), "dev:") && !strings.Contains(ref, "/") {
		script, err = LookupScriptDetails(ref)
	} else {
		script, err = findCatalogScript(ref)
		if err == nil {
			script = EnrichScriptDetails(script)
		} else if details, detailErr := LookupScriptDetails(ref); detailErr == nil {
			script, err = details, nil
		}
	}
	return script, err
}

// CatalogRequest describes a read-only lookup for Community Scripts CLI integration.
type CatalogRequest struct {
	Settings     *InstallerSettingsRequest `json:"settings,omitempty"`
	Mode         string                    `json:"mode"`
	Reference    string                    `json:"reference"`
	Plan         *CatalogPlan              `json:"plan,omitempty"`
	SkipURLCheck bool                      `json:"skip_url_check,omitempty"`
}

// CatalogPlan contains the display inputs for a redacted installer command preview.
type CatalogPlan struct {
	User           string        `json:"user"`
	GuestID        int           `json:"guest_id,omitempty"`
	Script         Script        `json:"script"`
	Env            []EnvOverride `json:"env,omitempty"`
	Preset         string        `json:"preset"`
	NonInteractive bool          `json:"non_interactive"`
}

// CatalogResult is the structured response from a catalog lookup.
type CatalogResult struct {
	Settings      *InstallerSettings `json:"settings,omitempty"`
	RemoteCommand string             `json:"remote_command,omitempty"`
	Scripts       []Script           `json:"scripts,omitempty"`
	Script        Script             `json:"script"`
}

// QueryCatalog processes CLI search, completion, inspection, and installer resolution.
func QueryCatalog(req CatalogRequest) (CatalogResult, error) {
	switch req.Mode {
	case "settings":
		if req.Settings == nil {
			return CatalogResult{}, fmt.Errorf("installer settings input is required")
		}
		settings, err := resolveInstallerSettings(*req.Settings)
		return CatalogResult{Settings: &settings}, err
	case "plan", "prepare":
		if req.Plan == nil {
			return CatalogResult{}, fmt.Errorf("installer plan inputs are required")
		}
		plan := req.Plan
		env := plan.Env
		if req.Mode == "plan" {
			env = RedactEnvOverrides(env)
		}
		preset := plan.Preset
		if plan.NonInteractive && strings.TrimSpace(preset) == "" {
			preset = "default"
			if plan.GuestID == 0 {
				preset = UnattendedPreset(plan.Script, false)
			}
		}
		if err := ValidateCatalogInstall(plan.Script); err != nil {
			return CatalogResult{}, err
		}
		if plan.GuestID != 0 && !plan.Script.SupportsGuestInstall() {
			return CatalogResult{}, fmt.Errorf("only addon scripts can run in an existing LXC")
		}
		var command string
		var err error
		if plan.GuestID != 0 {
			command, err = BuildRemoteInstallInLXCCommandWithEnv(plan.User, plan.GuestID, plan.Script, env, preset, plan.NonInteractive)
		} else {
			command, err = BuildRemoteInstallCommandWithMode(plan.User, plan.Script, env, preset, plan.NonInteractive)
		}
		return CatalogResult{RemoteCommand: command}, err
	case "show":
		script, err := InspectCatalogScript(req.Reference)
		return CatalogResult{Script: script}, err
	case "resolve":
		script, err := ResolveCatalogInstall(req.Reference, req.SkipURLCheck)
		return CatalogResult{Script: script}, err
	case "search", "complete":
		scripts, err := FetchScripts()
		if err != nil {
			return CatalogResult{}, err
		}
		if req.Mode == "search" {
			scripts = SearchScripts(scripts, req.Reference)
		} else {
			prefix := strings.ToLower(req.Reference)
			scripts = slices.DeleteFunc(slices.Clone(scripts), func(script Script) bool {
				return script.DiscoveryOnly || !strings.HasPrefix(strings.ToLower(script.Slug), prefix)
			})
		}
		return CatalogResult{Scripts: scripts}, nil
	default:
		return CatalogResult{}, fmt.Errorf("unsupported catalog mode %q", req.Mode)
	}
}
