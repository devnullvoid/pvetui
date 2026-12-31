package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

var errBack = errors.New("return to toolkit menu")

func runAutomation(decoder *json.Decoder, encoder *json.Encoder, input extensions.Input, inventory ansible.InventoryResult,
	settings inventorySettings, mode string, interactive bool,
) (extensions.Table, error) {
	title := runPing
	switch mode {
	case runAdhoc, "adhoc":
		title = runAdhoc
	case runPlaybook, "playbook":
		title = runPlaybook
	}
	values := maps.Clone(input.Values)
	if interactive {
		fields := automationForm(title, inventory.Hosts, defaultLimit(input.Inventory, inventory.Hosts, settings.DefaultLimitMode))
		if title == runPlaybook && input.Values["run-options"] != "" {
			var previous map[string]string
			if err := json.Unmarshal([]byte(input.Values["run-options"]), &previous); err != nil {
				return extensions.Table{}, fmt.Errorf("decode previous playbook options: %w", err)
			}
			previous["target"] = manualInventoryTarget
			restoreRunFields(fields, previous)
		}
		var err error
		values, err = promptRunOptions(decoder, encoder, "run-options", title, fields, inventory.Hosts)
		if err != nil {
			return extensions.Table{}, err
		}
	}
	limit, err := runLimit(values)
	if err != nil {
		return extensions.Table{}, err
	}
	timeout := 5 * time.Minute
	if title == runPlaybook {
		timeout = 20 * time.Minute
	}
	if value := strings.TrimSpace(values["timeout"]); value != "" {
		timeout, err = time.ParseDuration(value)
		if err != nil || timeout <= 0 || timeout > 30*time.Minute {
			return extensions.Table{}, fmt.Errorf("timeout must be a duration between zero and 30 minutes")
		}
	}
	playbook := strings.TrimSpace(values["playbook"])
	check := false
	if title == runPlaybook {
		if playbook == "" {
			return extensions.Table{}, fmt.Errorf("playbook path is required")
		}
		info, err := os.Stat(playbook)
		if err != nil {
			return extensions.Table{}, fmt.Errorf("open playbook: %w", err)
		}
		if !info.Mode().IsRegular() {
			return extensions.Table{}, fmt.Errorf("playbook path must be a regular file")
		}
		if raw := values["check"]; raw != "" {
			check, err = strconv.ParseBool(raw)
			if err != nil {
				return extensions.Table{}, fmt.Errorf("check mode must be true or false")
			}
		}
	}
	module := strings.TrimSpace(values["module"])
	if title == runPing && !interactive {
		module = "ping"
	}
	extra := automationExtraArgs(settings, values["extra-args"])
	terminal, err := automationTerminal(values["terminal"], extra)
	if err != nil {
		return extensions.Table{}, err
	}

	if inventory.Source == ansible.InventorySourceProxmox {
		inventory, err = resolveDynamicInventory(decoder, encoder, input.Inventory, settings, true)
		if err != nil {
			return extensions.Table{}, err
		}
	}
	adhoc := ansible.AdhocOptions{Pattern: "all", Module: module, ModuleArgs: values["module-args"], Limit: limit, ExtraArgs: extra}
	playbookOptions := ansible.PlaybookOptions{PlaybookPath: playbook, Limit: limit, ExtraArgs: extra, CheckMode: check}
	report, err := executeAutomation(decoder, encoder, title, timeout, interactive, terminal, inventory, settings, adhoc, playbookOptions)
	if interactive && title == runPlaybook {
		report.RepeatFields = []string{"run-options"}
	}
	return report, err
}

func automationExtraArgs(settings inventorySettings, raw string) []string {
	extra := slices.Clone(settings.ExtraArgs)
	if settings.AskPass {
		extra = append(extra, "--ask-pass")
	}
	if settings.AskBecomePass {
		extra = append(extra, "--ask-become-pass")
	}
	return append(extra, strings.Fields(raw)...)
}

func executeAutomation(decoder *json.Decoder, encoder *json.Encoder, title string, timeout time.Duration, interactive, terminal bool,
	inventory ansible.InventoryResult, settings inventorySettings, adhoc ansible.AdhocOptions, playbookOptions ansible.PlaybookOptions,
) (extensions.Table, error) {
	if terminal {
		return terminalAutomation(decoder, encoder, title, timeout, interactive, inventory, settings, adhoc, playbookOptions)
	}
	secrets := dynamicSecrets(inventory, settings)
	if title == bootstrapAccess || title == bootstrapDryRun {
		secrets = append(secrets, strings.TrimSpace(settings.Bootstrap.Password))
	}
	return runWithOutput(decoder, encoder, title, timeout, interactive, secrets,
		func(ctx context.Context, stream ansible.OutputLineHandler) ansible.CommandResult {
			runner := ansible.NewRunner()
			runner.SetEnv(settings.Env)
			if playbookOptions.PlaybookPath != "" {
				return runner.RunPlaybookInventory(ctx, inventory, playbookOptions, stream)
			}
			return runner.RunAdhocInventory(ctx, inventory, adhoc, stream)
		})
}

func runWithOutput(decoder *json.Decoder, encoder *json.Encoder, title string, timeout time.Duration, interactive bool,
	secrets []string, run func(context.Context, ansible.OutputLineHandler) ansible.CommandResult,
) (extensions.Table, error) {
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	replacements := make([]string, 0, len(secrets)*2)
	for _, secret := range secrets {
		if secret != "" {
			replacements = append(replacements, secret, "[redacted]")
		}
	}
	redact := strings.NewReplacer(replacements...).Replace
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	go func() {
		// Once prompting is done, the next message should be EOF from a canceled host.
		_ = decoder.Decode(new(json.RawMessage))
		cancel()
	}()
	if err := encoder.Encode(map[string]string{"type": "progress", "message": title}); err != nil {
		return extensions.Table{}, err
	}

	var mu sync.Mutex
	lines := 0
	stream := func(line string) {
		mu.Lock()
		defer mu.Unlock()
		if lines < 192 {
			line = extensions.PlainText(redact(line))
			if len(line) > 1024 {
				line = line[:1024]
			}
			if err := encoder.Encode(map[string]string{"type": "progress", "message": line}); err != nil {
				cancel()
			}
		}
		lines++
	}

	command := run(ctx, stream)
	result := extensions.Table{
		Title: title + " · Result", Columns: []string{"Output"}, OutputView: true, RepeatOnClose: interactive,
		Rows: [][]string{{"Duration: " + command.Duration.Round(time.Millisecond).String()}},
	}
	if command.Err != nil {
		result.Title = title + " · Failed"
		result.CommandFailed = true
		err := command.Err
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		result.Rows = append(result.Rows, []string{redact(err.Error())})
	}
	for _, line := range strings.SplitN(redact(command.Output), "\n", 5000) {
		result.Rows = append(result.Rows, []string{line})
	}
	return result, nil
}

func automationForm(title string, hosts []ansible.InventoryHost, limit string) []extensions.FormField {
	var fields []extensions.FormField
	timeout := "5m"
	switch title {
	case runPlaybook:
		timeout = "20m"
		fields = append(fields, extensions.FormField{ID: "playbook", Label: "Playbook"})
	case runPing, runAdhoc:
		module := "command"
		if title == runPing {
			module = "ping"
		}
		fields = append(fields, extensions.FormField{ID: "module", Label: "Module", Value: module},
			extensions.FormField{ID: "module-args", Label: "Module Args"})
	}
	fields = append(fields, targetingFields(hosts, limit)...)
	if title == bootstrapAccess {
		fields = append(fields, boolSetting("check", "Dry Run (--check)", true),
			extensions.FormField{ID: "timeout", Label: "Timeout", Value: timeout},
			extensions.FormField{ID: "extra-args", Label: "Extra Args"})
	} else {
		fields = append(fields, extensions.FormField{ID: "extra-args", Label: "Extra Args"})
		if title == runPlaybook {
			fields = append(fields, boolSetting("check", "Check Mode", false))
		}
		fields = append(fields, extensions.FormField{ID: "timeout", Label: "Timeout", Value: timeout})
	}
	return append(fields, extensions.FormField{ID: "terminal", Label: "Terminal", Value: "auto", Choices: []string{"auto", "true", "false"}})
}

func targetingFields(hosts []ansible.InventoryHost, limit string) []extensions.FormField {
	scopes := []string{"all", "nodes", "guests"}
	scopeLimits := map[string]string{"all": "all", "nodes": "proxmox_nodes", "guests": "proxmox_guests"}
	scope := "all"
	targets := []string{manualInventoryTarget}
	fills := make(map[string]string)
	for _, option := range scopes {
		if limit == scopeLimits[option] {
			scope = option
		}
		label := "Scope: " + option
		targets = append(targets, label)
		fills[label] = scopeLimits[option]
	}
	extras := make(map[string]string)
	for _, host := range hosts {
		extras["Host: "+host.Alias] = host.Alias
		for _, group := range host.GroupNames {
			extras["Group: "+group] = group
		}
	}
	search := ""
	if len(extras) != 0 {
		search = searchInventoryTarget
		targets = append(targets, search)
	}
	for _, label := range slices.Sorted(maps.Keys(extras)) {
		if len(targets) == 32 {
			break
		}
		if len(label) <= 128 {
			targets = append(targets, label)
			fills[label] = extras[label]
		}
	}
	return []extensions.FormField{
		{ID: "scope", Label: "Scope", Value: scope, Choices: scopes, FillField: "limit", FillValues: scopeLimits},
		{ID: "limit", Label: "Limit", Value: limit},
		{ID: "target", Label: "Target", Value: manualInventoryTarget, Choices: targets, FillField: "limit", FillValues: fills, SubmitChoice: search},
	}
}

const manualInventoryTarget = "(manual/custom)"

func promptRunOptions(decoder *json.Decoder, encoder *json.Encoder, field, title string, fields []extensions.FormField, hosts []ansible.InventoryHost) (map[string]string, error) {
	for {
		values, err := promptForm(decoder, encoder, field, title, "Run", fields)
		if err != nil {
			return nil, err
		}
		if values == nil {
			return nil, errBack
		}
		if values["target"] != searchInventoryTarget {
			// Scope and Target are shortcuts in the TUI. The visible Limit is editable.
			delete(values, "target")
			if strings.TrimSpace(values["limit"]) != "" {
				values["scope"] = "limit"
			}
			return values, nil
		}
		if err := chooseInventoryTarget(decoder, encoder, values, hosts); err != nil {
			if !errors.Is(err, errBack) {
				return nil, err
			}
		} else {
			values["limit"] = values["target"]
		}
		values["target"] = manualInventoryTarget
		restoreRunFields(fields, values)
	}
}

func restoreRunFields(fields []extensions.FormField, values map[string]string) {
	for i := range fields {
		field := &fields[i]
		if value, ok := values[field.ID]; ok && (len(field.Choices) == 0 || slices.Contains(field.Choices, value)) {
			field.Value = value
		}
	}
}

const searchInventoryTarget = "Find a host or group…"

func chooseInventoryTarget(decoder *json.Decoder, encoder *json.Encoder, values map[string]string, hosts []ansible.InventoryHost) error {
	if values["target"] != searchInventoryTarget {
		return nil
	}
	targets := make(map[string]struct{}, len(hosts))
	for _, host := range hosts {
		targets[host.Alias] = struct{}{}
		for _, group := range host.GroupNames {
			targets[group] = struct{}{}
		}
	}
	choices := slices.Sorted(maps.Keys(targets))
	if len(choices) > 2048 {
		query, err := toolkitPrompt(decoder, encoder, "target-search", map[string]any{"title": "Filter hosts or groups", "allow_back": true})
		if err != nil {
			return err
		}
		query = strings.ToLower(strings.TrimSpace(query))
		if query == "" {
			return errBack
		}
		choices = slices.DeleteFunc(choices, func(choice string) bool {
			return !strings.Contains(strings.ToLower(choice), query)
		})
	}
	if len(choices) == 0 || len(choices) > 2048 {
		return fmt.Errorf("no selectable targets for this search; refine the search or enter a limit")
	}
	selected, err := toolkitPrompt(decoder, encoder, "target-choice", map[string]any{
		"title": "Choose a host or group", "choices": choices, "filter": true, "allow_back": true,
	})
	if err != nil {
		return err
	}
	if selected == "" {
		return errBack
	}
	values["target"] = selected
	return nil
}

func runLimit(values map[string]string) (string, error) {
	if target := values["target"]; target != "" && target != "Custom limit or scope" {
		return target, nil
	}
	switch values["scope"] {
	case "", "limit":
		if limit := strings.TrimSpace(values["limit"]); limit != "" {
			return limit, nil
		}
		return "all", nil
	case "all":
		return "all", nil
	case "nodes":
		return "proxmox_nodes", nil
	case "guests":
		return "proxmox_guests", nil
	default:
		return "", fmt.Errorf("scope must be limit, all, nodes, or guests")
	}
}

func defaultLimit(inventory *extensions.Inventory, hosts []ansible.InventoryHost, mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "none":
		return ""
	case "all":
		return "all"
	}
	for _, host := range hosts {
		if guest := inventory.SelectedGuest; guest != nil && host.Vars["pvetui_kind"] == "guest" &&
			host.Vars["pvetui_guest_id"] == strconv.Itoa(guest.ID) && host.Vars["pvetui_node"] == guest.Node &&
			host.Vars["pvetui_source_profile"] == guest.SourceProfile {
			return host.Alias
		}
		if node := inventory.SelectedNode; node != nil && host.Vars["pvetui_kind"] == "node" &&
			host.Vars["pvetui_node"] == node.Name && host.Vars["pvetui_source_profile"] == node.SourceProfile {
			return host.Alias
		}
	}
	return ""
}
