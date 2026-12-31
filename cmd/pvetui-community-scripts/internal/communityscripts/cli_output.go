package communityscripts

import (
	"fmt"
	"strings"
)

// ScriptOutput represents script metadata in CLI results.
type ScriptOutput struct {
	Name          string   `json:"name"`
	Slug          string   `json:"slug"`
	Description   string   `json:"description,omitempty"`
	Categories    []string `json:"categories,omitempty"`
	Type          string   `json:"type"`
	SourceType    string   `json:"source_type,omitempty"`
	Target        string   `json:"target,omitempty"`
	ScriptPath    string   `json:"script_path"`
	SourceRepo    string   `json:"source_repo"`
	ScriptURL     string   `json:"script_url"`
	Website       string   `json:"website,omitempty"`
	Documentation string   `json:"documentation,omitempty"`
	ConfigPath    string   `json:"config_path,omitempty"`
	InterfacePort int      `json:"interface_port,omitempty"`
	Updateable    bool     `json:"updateable"`
	Privileged    bool     `json:"privileged"`
	IsDev         bool     `json:"is_dev"`
	IsDisabled    bool     `json:"is_disabled"`
	IsDeleted     bool     `json:"is_deleted"`
	DiscoveryOnly bool     `json:"discovery_only,omitempty"`
	DateCreated   string   `json:"date_created,omitempty"`
}

// DescribeScript returns the public CLI representation of a script.
func DescribeScript(script Script) ScriptOutput {
	sourceRepo := "community-scripts/ProxmoxVE"
	if script.IsDev {
		sourceRepo = "community-scripts/DevScripts"
	}

	return ScriptOutput{
		Name:          script.Name,
		Slug:          script.Slug,
		Description:   script.Description,
		Categories:    append([]string(nil), script.Categories...),
		Type:          script.Type,
		SourceType:    script.SourceType,
		Target:        script.Target,
		ScriptPath:    script.ScriptPath,
		SourceRepo:    sourceRepo,
		ScriptURL:     RawScriptURL(script),
		Website:       script.Website,
		Documentation: script.Documentation,
		ConfigPath:    script.ConfigPath,
		InterfacePort: script.InterfacePort,
		Updateable:    script.Updateable,
		Privileged:    script.Privileged,
		IsDev:         script.IsDev,
		IsDisabled:    script.IsDisabled,
		IsDeleted:     script.IsDeleted,
		DiscoveryOnly: script.DiscoveryOnly,
		DateCreated:   script.DateCreated,
	}
}

// ScriptDetailRows returns the rows shown by the CLI details command.
func ScriptDetailRows(script ScriptOutput) [][]string {
	rows := [][]string{
		{"Name", script.Name},
		{"Slug", script.Slug},
		{"Type", script.Type},
		{"Source Type", script.SourceType},
		{"Target", script.Target},
		{"Description", script.Description},
		{"Categories", strings.Join(script.Categories, ", ")},
		{"Source Repo", script.SourceRepo},
		{"Script Path", script.ScriptPath},
		{"Script URL", script.ScriptURL},
		{"Website", script.Website},
		{"Documentation", script.Documentation},
		{"Config Path", script.ConfigPath},
		{"Interface Port", fmt.Sprintf("%d", script.InterfacePort)},
		{"Updateable", fmt.Sprintf("%t", script.Updateable)},
		{"Privileged", fmt.Sprintf("%t", script.Privileged)},
		{"Development", fmt.Sprintf("%t", script.IsDev)},
		{"Disabled", fmt.Sprintf("%t", script.IsDisabled)},
		{"Deleted", fmt.Sprintf("%t", script.IsDeleted)},
	}
	if script.DiscoveryOnly {
		rows = append(rows, []string{"Catalog", "GitHub fallback (discovery only)"})
	}
	return rows
}
