// Command pvetui-community-scripts searches the public Community Scripts catalog.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func main() {
	if err := report(os.Stdin, os.Stdout, communityscripts.FetchScripts, communityscripts.EnrichScriptDetails); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func report(in io.Reader, out io.Writer, fetch func() ([]communityscripts.Script, error), enrich func(communityscripts.Script) communityscripts.Script) error {
	var request extensions.Request
	decoder := json.NewDecoder(in)
	if err := decoder.Decode(&request); err != nil {
		return fmt.Errorf("decode catalog request: %w", err)
	}
	if request.ProtocolVersion == 1 && request.Action == "defaults" {
		return editDefaults(decoder, json.NewEncoder(out), request.Input, request.DataDir)
	}
	if request.ProtocolVersion == 1 && request.Action == "stack-installer" {
		var input extensions.StackRequest
		if err := json.Unmarshal(request.Input, &input); err != nil {
			return err
		}
		encoder := json.NewEncoder(out)
		result, err := prepareStackInstaller(input)
		if err != nil {
			return encoder.Encode(map[string]string{"type": "error", "message": err.Error()})
		}
		return encoder.Encode(map[string]any{"type": "result", "result": result})
	}
	if request.ProtocolVersion == 1 && (request.Action == "cli" || request.Action == "cli-install") {
		var input extensions.CLIRequest
		if err := json.Unmarshal(request.Input, &input); err != nil {
			return fmt.Errorf("decode CLI request: %w", err)
		}
		encoder := json.NewEncoder(out)
		if !input.Complete && (input.Command == "install") != (request.Action == "cli-install") {
			return encoder.Encode(map[string]string{"type": "error", "message": "invalid CLI action binding"})
		}
		result, err := runCatalogCLI(decoder, encoder, input, request.DataDir)
		if err != nil {
			return encoder.Encode(map[string]string{"type": "error", "message": err.Error()})
		}
		return encoder.Encode(map[string]any{"type": "result", "result": result})
	}
	if request.ProtocolVersion == 1 && request.Action == "catalog" {
		var input communityscripts.CatalogRequest
		if err := json.Unmarshal(request.Input, &input); err != nil {
			return fmt.Errorf("decode CLI catalog input: %w", err)
		}
		encoder := json.NewEncoder(out)
		result, err := communityscripts.QueryCatalog(input)
		if err != nil {
			return encoder.Encode(map[string]string{"type": "error", "message": err.Error()})
		}
		return encoder.Encode(map[string]any{"type": "result", "result": result})
	}
	if request.ProtocolVersion != 1 || (request.Action != "install" && request.Action != "install-guest") {
		return fmt.Errorf("unsupported catalog request")
	}
	var input extensions.Input
	if err := json.Unmarshal(request.Input, &input); err != nil {
		return fmt.Errorf("decode search input: %w", err)
	}
	query := strings.TrimSpace(input.Values["query"])
	encoder := json.NewEncoder(out)
	failure := func(err error) error {
		return encoder.Encode(map[string]string{"type": "error", "message": err.Error()})
	}
	guest := request.Action == "install-guest"
	if guest && (input.Guest == nil || input.Guest.Type != "lxc") {
		return failure(fmt.Errorf("an LXC target is required"))
	}
	path := strings.TrimSpace(input.Values["path"])
	if confirm, specified := input.Values["update"]; specified {
		if confirm != "yes" || query != "" || path != "" || !guest {
			return failure(fmt.Errorf("update requires a guest and --set update=yes without a query or path"))
		}
		target := input.Guest
		if !communityscripts.CanUpdateLXC(target.ID, target.Type, target.Status, target.Tags, target.Template) {
			return failure(fmt.Errorf("updates require a running LXC tagged as a Community Scripts guest"))
		}
		message, err := runTerminalOperation(decoder, encoder, "update", communityscripts.LXCUpdateCommand)
		if err != nil {
			return failure(err)
		}
		if message != "" {
			return failure(fmt.Errorf("update command failed: %s", message))
		}
		return writeUpdateResult(encoder)
	}
	interactive := query == "" && path == ""
	if interactive {
		return browse(decoder, encoder, input, request.DataDir, fetch, enrich, failure)
	}
	if path != "" {
		script, err := communityscripts.ParseRepositoryScript(strings.TrimSpace(path))
		if err != nil {
			return failure(err)
		}
		if guest && !script.SupportsGuestInstall() {
			return failure(fmt.Errorf("only tools/addon scripts can run inside an existing LXC"))
		}
		return encoder.Encode(extensions.Table{Title: "Community Scripts • " + script.Name, Columns: []string{"Field", "Value"}, Rows: detailRows(enrich(script)), OutputView: true})
	}
	query = strings.TrimSpace(query)
	scripts, err := loadCatalog(encoder, fetch)
	if err != nil {
		return failure(err)
	}
	table := extensions.Table{
		Title:   "Community Scripts • Search",
		Columns: []string{"Name", "Reference", "Type", "Target", "Source", "Description"},
		Rows:    make([][]string, 0),
	}
	matches := catalogMatches(scripts, query, "", guest)
	for _, script := range matches {
		reference, source := catalogReference(script)
		table.Rows = append(table.Rows, []string{script.Name, reference, script.Type, script.Target, source, script.Description})
	}
	return encoder.Encode(table)
}

func loadCatalog(encoder *json.Encoder, fetch func() ([]communityscripts.Script, error)) ([]communityscripts.Script, error) {
	if err := encoder.Encode(map[string]string{"type": "progress", "message": "Reading Community Scripts catalog"}); err != nil {
		return nil, fmt.Errorf("send catalog progress: %w", err)
	}
	return fetch()
}

func catalogMatches(scripts []communityscripts.Script, query, category string, guest bool) []communityscripts.Script {
	matches := communityscripts.SearchScripts(scripts, query)
	return slices.DeleteFunc(matches, func(script communityscripts.Script) bool {
		return (category != "" && script.Type != category && !strings.HasPrefix(script.ScriptPath, category+"/")) ||
			(guest && !script.SupportsGuestInstall())
	})
}

var errInstalled = errors.New("installation completed")
var errUpdated = errors.New("update command finished")

func browse(decoder *json.Decoder, encoder *json.Encoder, input extensions.Input, dataDir string, fetch func() ([]communityscripts.Script, error), enrich func(communityscripts.Script) communityscripts.Script, failure func(error) error) (result error) {
	defer func() {
		if errors.Is(result, errInstalled) {
			result = encoder.Encode(extensions.Table{
				Title: "Community Scripts", Columns: []string{"Status"},
				Rows: [][]string{{"Installation completed successfully."}}, OutputView: true,
			})
		} else if errors.Is(result, errUpdated) {
			result = writeUpdateResult(encoder)
		} else if result != nil {
			result = failure(result)
		}
	}()

	var catalog []communityscripts.Script
	loaded := false
	guest := input.Guest != nil
	modes := browseModes(guest)
	if target := input.Guest; target != nil && communityscripts.CanUpdateLXC(target.ID, target.Type, target.Status, target.Tags, target.Template) {
		modes = append([]string{"Update"}, modes...)
	}
	for {
		mode, err := prompt(decoder, encoder, "mode", modes, false, false, "")
		if err != nil {
			return err
		}
		if !slices.Contains(modes, mode) {
			return fmt.Errorf("unknown catalog category")
		}
		if mode == "Update" {
			if err := previewUpdate(decoder, encoder, input); err != nil {
				return err
			}
			continue
		}
		if mode == "Install by path" {
			if err := browsePath(decoder, encoder, input, dataDir, enrich); err != nil {
				return err
			}
			continue
		}
		category := ""
		for _, item := range communityscripts.GetScriptCategories() {
			if mode == item.Name {
				category = item.Path
			}
		}
		if !loaded {
			catalog, err = loadCatalog(encoder, fetch)
			if err != nil {
				return err
			}
			loaded = true
		}
		if err := browseMatches(decoder, encoder, catalogMatches(catalog, "", category, guest), enrich, input, dataDir); err != nil {
			return err
		}
	}
}

func browsePath(decoder *json.Decoder, encoder *json.Encoder, input extensions.Input, dataDir string, enrich func(communityscripts.Script) communityscripts.Script) error {
	for {
		path, err := prompt(decoder, encoder, "path", nil, true, false, "")
		if err != nil || path == "" {
			return err
		}
		script, err := communityscripts.ParseRepositoryScript(strings.TrimSpace(path))
		if err == nil && input.Guest != nil && !script.SupportsGuestInstall() {
			err = fmt.Errorf("only tools/addon scripts can run inside an existing LXC")
		}
		if err != nil {
			if _, err := prompt(decoder, encoder, "path", nil, true, false, err.Error()); err != nil {
				return err
			}
			continue
		}
		if err := previewScript(decoder, encoder, enrich(script), input, dataDir); err != nil {
			return err
		}
	}
}

func browseMatches(decoder *json.Decoder, encoder *json.Encoder, matches []communityscripts.Script, enrich func(communityscripts.Script) communityscripts.Script, input extensions.Input, dataDir string) error {
	if len(matches) == 0 {
		_, err := prompt(decoder, encoder, "script", nil, true, false, "No matching scripts")
		return err
	}
	choices := make([]string, len(matches))
	for i, script := range matches {
		reference, _ := catalogReference(script)
		choices[i] = fmt.Sprintf("%d. %s [%s]", i+1, extensions.PlainText(script.Name), extensions.PlainText(reference))
	}
	for {
		selection, err := prompt(decoder, encoder, "script", choices, true, true, "")
		if err != nil || selection == "" {
			return err
		}
		index := slices.Index(choices, selection)
		if index < 0 {
			return fmt.Errorf("script selection is outside the search results")
		}
		if err := previewScript(decoder, encoder, enrich(matches[index]), input, dataDir); err != nil {
			return err
		}
	}
}

func previewScript(decoder *json.Decoder, encoder *json.Encoder, script communityscripts.Script, input extensions.Input, dataDir string) error {
	var text strings.Builder
	fmt.Fprintln(&text, script.Name)
	for _, row := range detailRows(script) {
		fmt.Fprintf(&text, "%s: %s\n", row[0], row[1])
	}
	if input.Node != "" {
		fmt.Fprintf(&text, "\nTarget node: %s\n", input.Node)
	}
	if input.Guest != nil {
		fmt.Fprintf(&text, "Target LXC: %s (ID %d)\n", input.Guest.Name, input.Guest.ID)
	}
	if input.SourceProfile != "" {
		fmt.Fprintf(&text, "Connection profile: %s\n", input.SourceProfile)
	}
	guest := input.Guest != nil
	var actions []string
	var installEnv []communityscripts.EnvOverride
	if !script.IsDisabled && !script.IsDeleted && script.ScriptPath != "" && (!guest || script.SupportsGuestInstall()) {
		actions = append(actions, "Install")
		if !guest && communityscripts.UnattendedPreset(script, false) == "generated" {
			settings, err := communityscripts.LoadProfileDefaultsAt(dataDir, input.SourceProfile, input.LegacyProfiles[input.SourceProfile])
			var configured bool
			if err == nil {
				installEnv, configured, err = communityscripts.ProfileInstallEnv(settings, nil)
			}
			switch {
			case err != nil:
				fmt.Fprintf(&text, "\nProfile defaults unavailable: %s\n", err)
			case configured:
				actions = append(actions, "Install with profile defaults")
				fmt.Fprintln(&text, "\nSettings applied by Install with profile defaults:")
				for _, value := range communityscripts.RedactEnvOverrides(installEnv) {
					fmt.Fprintf(&text, "  %s=%s\n", value.Name, value.Value)
				}
				fmt.Fprintln(&text, "The installer may prompt for storage that you leave unset.")
			default:
				fmt.Fprintln(&text, "\nNo Community Scripts defaults are configured for this profile.")
			}
		}
	}
	choice, err := prompt(decoder, encoder, "install-choice", actions, true, false, text.String())
	if err != nil || choice == "" {
		return err
	}
	if !slices.Contains(actions, choice) {
		return fmt.Errorf("invalid install choice")
	}
	reference := script.ScriptPath
	if script.IsDev {
		reference = "dev:" + reference
	}
	preset := ""
	if choice == "Install with profile defaults" {
		preset = "default"
	} else {
		installEnv = nil
	}
	command, err := prepareTUIInstall(input, reference, installEnv, preset, communityscripts.VerifyScriptURL)
	failure := ""
	if err != nil {
		failure = err.Error()
	} else {
		failure, err = runTerminalOperation(decoder, encoder, "install", command)
		if err != nil {
			return err
		}
	}
	if failure == "" {
		return errInstalled
	}
	_, err = prompt(decoder, encoder, "install-choice", nil, true, false, "Installation failed\n\n"+failure)
	return err
}

func writeUpdateResult(encoder *json.Encoder) error {
	return encoder.Encode(extensions.Table{
		Title: "Community Scripts", Columns: []string{"Status"},
		Rows: [][]string{{"Update command finished. The upstream output shows whether an update was applied."}}, OutputView: true,
	})
}

func previewUpdate(decoder *json.Decoder, encoder *json.Encoder, input extensions.Input) error {
	guest := input.Guest
	preview := fmt.Sprintf("Target LXC: %s (ID %d)\nTarget node: %s\nConnection profile: %s\n\nRun the updater already installed in this container. Review any prompts and advisories in the SSH session.", guest.Name, guest.ID, input.Node, input.SourceProfile)
	choice, err := prompt(decoder, encoder, "update-choice", []string{"Run update"}, true, false, preview)
	if err != nil || choice == "" {
		return err
	}
	if choice != "Run update" {
		return fmt.Errorf("invalid update choice")
	}
	failure, err := runTerminalOperation(decoder, encoder, "update", communityscripts.LXCUpdateCommand)
	if err != nil {
		return err
	}
	if failure == "" {
		return errUpdated
	}
	_, err = prompt(decoder, encoder, "update-choice", nil, true, false, "Update command failed\n\n"+failure)
	return err
}

func runTerminalOperation(decoder *json.Decoder, encoder *json.Encoder, id, command string) (string, error) {
	request := map[string]any{"type": "host_request", "id": id, "operation": extensions.TargetTerminalOperation, "command": command}
	if err := encoder.Encode(request); err != nil {
		return "", fmt.Errorf("request Community Scripts operation: %w", err)
	}
	var reply struct {
		Type   string `json:"type"`
		ID     string `json:"id"`
		Error  string `json:"error"`
		Result bool   `json:"result"`
	}
	if err := decoder.Decode(&reply); err != nil {
		return "", fmt.Errorf("read Community Scripts response: %w", err)
	}
	if reply.Type != "host_response" || reply.ID != id || !reply.Result && reply.Error == "" {
		return "", fmt.Errorf("unexpected Community Scripts response")
	}
	return reply.Error, nil
}

func browseModes(guest bool) []string {
	modes := []string{"Search All Scripts", "Install by path"}
	for _, category := range communityscripts.GetScriptCategories() {
		if !guest || category.Path == "tools" {
			modes = append(modes, category.Name)
		}
	}
	return modes
}

func detailRows(script communityscripts.Script) [][]string {
	reference, source := catalogReference(script)
	rows := [][]string{{"Reference", reference}, {"Source", source}, {"Type", script.Type}, {"Target", script.Target}}
	for _, row := range [][]string{
		{"Repository path", script.ScriptPath},
		{"Description", script.Description},
		{"Categories", strings.Join(script.Categories, ", ")},
		{"Documentation", script.Documentation},
		{"Website", script.Website},
		{"Status", scriptStatus(script)},
	} {
		if row[1] != "" {
			rows = append(rows, row)
		}
	}
	return rows
}

func scriptStatus(script communityscripts.Script) string {
	switch {
	case script.IsDeleted:
		return "Deleted"
	case script.IsDisabled:
		return "Disabled"
	default:
		return ""
	}
}

func catalogReference(script communityscripts.Script) (string, string) {
	if script.DiscoveryOnly {
		return script.ScriptPath, "GitHub (discovery only)"
	}
	return script.Slug, "Public index"
}

func prompt(decoder *json.Decoder, encoder *json.Encoder, field string, choices []string, back, filter bool, preview string) (string, error) {
	if err := encoder.Encode(map[string]any{"type": "host_request", "id": field, "operation": "ui.prompt", "field": field, "choices": choices, "allow_back": back, "filter": filter, "preview": preview}); err != nil {
		return "", fmt.Errorf("request %s input: %w", field, err)
	}
	return readPromptReply(decoder, field)
}

func readPromptReply(decoder *json.Decoder, field string) (string, error) {
	var reply struct {
		Type   string `json:"type"`
		ID     string `json:"id"`
		Error  string `json:"error"`
		Result string `json:"result"`
	}
	if err := decoder.Decode(&reply); err != nil {
		return "", fmt.Errorf("read %s input: %w", field, err)
	}
	if reply.Type != "host_response" || reply.ID != field {
		return "", fmt.Errorf("unexpected host response for %s", field)
	}
	if reply.Error != "" {
		return "", fmt.Errorf("%s", reply.Error)
	}
	return reply.Result, nil
}
