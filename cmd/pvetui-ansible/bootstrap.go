package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/wire"
)

const (
	bootstrapAccess = "Bootstrap Access"
	bootstrapDryRun = "Bootstrap Dry Run"
)

func runBootstrap(decoder *json.Decoder, encoder *json.Encoder, input wire.Input, inventory ansible.InventoryResult,
	settings inventorySettings, interactive, direct bool,
) (wire.Table, error) {
	if inventory.Source == ansible.InventorySourceProxmox {
		return wire.Table{}, fmt.Errorf("bootstrap access requires the pvetui inventory source")
	}
	cfg := settings.Bootstrap
	if !cfg.Enabled {
		return wire.Table{}, fmt.Errorf("enable bootstrap in Bootstrap Settings before running it")
	}
	if cfg.ExcludeWindowsGuests {
		snapshot := *input.Inventory
		snapshot.Guests = slices.DeleteFunc(slices.Clone(snapshot.Guests), func(guest wire.Guest) bool {
			return ansible.IsWindowsGuest(guest.Type, guest.OSType, guest.Name)
		})
		input.Inventory = &snapshot
		inventory = renderInventory(&snapshot, settings)
	}
	if len(inventory.Hosts) == 0 {
		return wire.Table{}, fmt.Errorf("bootstrap inventory contains no eligible hosts")
	}
	values := input.Values
	if interactive {
		fields := []wire.FormField{{ID: "method", Label: "Method", Value: "Direct", Choices: []string{"Direct", "Ansible Playbook"}}}
		fields = append(fields, automationForm(bootstrapAccess, inventory.Hosts, "")...)
		for i := range fields {
			switch fields[i].ID {
			case "timeout":
				fields[i].Value = cfg.Timeout
			case "check":
				fields[i].Value = strconv.FormatBool(cfg.DryRunDefault)
			}
		}
		var err error
		values, err = promptRunOptions(decoder, encoder, "bootstrap-run", bootstrapAccess, fields, inventory.Hosts)
		if err != nil {
			return wire.Table{}, err
		}
		direct = values["method"] == "Direct"
	}
	limit, err := runLimit(values)
	if err != nil {
		return wire.Table{}, err
	}
	dryRun := true
	if raw := values["check"]; raw != "" {
		switch raw {
		case "true":
		case "false":
			dryRun = false
		default:
			return wire.Table{}, fmt.Errorf("check must be true or false")
		}
	}
	rawTimeout := strings.TrimSpace(values["timeout"])
	if rawTimeout == "" {
		rawTimeout = strings.TrimSpace(cfg.Timeout)
	}
	timeout := 2 * time.Minute
	if rawTimeout != "" {
		timeout, err = time.ParseDuration(rawTimeout)
		if err != nil || timeout <= 0 || timeout > 30*time.Minute {
			return wire.Table{}, fmt.Errorf("timeout must be a positive duration of at most 30 minutes")
		}
	}
	if !dryRun && interactive {
		confirm, err := toolkitPrompt(decoder, encoder, "bootstrap-run", map[string]any{
			"title": "Apply Bootstrap Access", "choices": []string{"Cancel", "Apply"},
			"preview":    fmt.Sprintf("This will apply bootstrap access changes to the target limit %s.", limit),
			"allow_back": true,
		})
		if err != nil {
			return wire.Table{}, err
		}
		if confirm != "Apply" {
			return wire.Table{}, errBack
		}
	}
	if direct {
		return runDirectBootstrap(decoder, encoder, input.Inventory, settings, limit, dryRun, timeout, interactive)
	}
	extra := automationExtraArgs(settings, values["extra-args"])
	if cfg.Parallelism > 0 {
		extra = append(extra, "--forks", strconv.Itoa(cfg.Parallelism))
	}
	terminal, err := automationTerminal(values["terminal"], extra)
	if err != nil {
		return wire.Table{}, err
	}

	content, err := ansible.BuildBootstrapPlaybook(cfg)
	if err != nil {
		return wire.Table{}, err
	}
	path, cleanup, err := ansible.StageBootstrapPlaybook(content)
	if err != nil {
		return wire.Table{}, fmt.Errorf("stage bootstrap playbook: %w", err)
	}
	defer cleanup()

	title := bootstrapAccess
	if dryRun {
		title = bootstrapDryRun
	}
	opts := ansible.PlaybookOptions{PlaybookPath: path, Limit: limit, CheckMode: dryRun, ExtraArgs: extra}
	return executeAutomation(decoder, encoder, title, timeout, interactive, terminal, inventory, settings, ansible.AdhocOptions{}, opts)
}
