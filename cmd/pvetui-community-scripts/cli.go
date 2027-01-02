package main

import (
	"encoding/json"
	"fmt"

	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/wire"
)

func runCatalogCLI(decoder *json.Decoder, encoder *json.Encoder, request wire.CLIRequest, dataDir string) (wire.CLIResult, error) {
	var result wire.CLIResult
	if request.Complete {
		catalog, err := communityscripts.QueryCatalog(communityscripts.CatalogRequest{Mode: "complete", Reference: request.Prefix})
		if err != nil {
			return result, err
		}
		for _, script := range catalog.Scripts {
			result.Candidates = append(result.Candidates, script.Slug+"\t"+script.Name)
		}
		return result, nil
	}
	if (request.Command == "plan" || request.Command == "install") && len(request.Args) == 1 {
		return runInstallerCLI(decoder, encoder, request, dataDir)
	}
	if len(request.Args) != 1 || request.Command != "search" && request.Command != "show" {
		return result, fmt.Errorf("unsupported catalog invocation")
	}
	catalog, err := communityscripts.QueryCatalog(communityscripts.CatalogRequest{Mode: request.Command, Reference: request.Args[0]})
	if err != nil {
		return result, err
	}
	if request.Command == "show" {
		script := communityscripts.DescribeScript(catalog.Script)
		result.JSON, err = json.Marshal(script)
		result.Columns = []string{"FIELD", "VALUE"}
		result.Rows = communityscripts.ScriptDetailRows(script)
		return result, err
	}
	scripts := make([]communityscripts.ScriptOutput, 0, len(catalog.Scripts))
	result.Columns = []string{"NAME", "REFERENCE", "TYPE", "TARGET", "SOURCE", "DESCRIPTION"}
	for _, item := range catalog.Scripts {
		script := communityscripts.DescribeScript(item)
		scripts = append(scripts, script)
		state, reference := "prod", script.Slug
		switch {
		case script.DiscoveryOnly:
			state, reference = "GitHub (discovery only)", script.ScriptPath
		case script.IsDev:
			state = "dev"
		}
		result.Rows = append(result.Rows, []string{script.Name, reference, script.Type, script.Target, state, script.Description})
	}
	if len(scripts) == 0 {
		result.Message = fmt.Sprintf("No results found for %q. Development scripts may not be indexed; try community-scripts show dev:<slug>.", request.Args[0])
	}
	result.JSON, err = json.Marshal(scripts)
	return result, err
}
