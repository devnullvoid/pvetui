package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

type directTarget struct {
	ref    extensions.InventoryTarget
	alias  string
	skip   string
	canSSH bool
}

func runDirectBootstrap(decoder *json.Decoder, encoder *json.Encoder, snapshot *extensions.Inventory,
	settings inventorySettings, limit string, dryRun bool, timeout time.Duration, interactive bool,
) (extensions.Table, error) {
	cfg := settings.Bootstrap
	key, err := ansible.BootstrapPublicKey(cfg)
	if err != nil {
		return extensions.Table{}, err
	}
	script, err := ansible.BuildDirectBootstrapScript(cfg, key, dryRun)
	if err != nil {
		return extensions.Table{}, err
	}
	// Inventory variables may override display variables, so build execution identities from the snapshot.
	targetSettings := settings
	targetSettings.InventoryVars = nil
	targets := directTargets(snapshot, renderInventory(snapshot, targetSettings).Hosts, limit)
	if len(targets) == 0 {
		return extensions.Table{}, fmt.Errorf("no matching direct bootstrap targets")
	}
	title := "Bootstrap Access (Direct)"
	if dryRun {
		title = "Bootstrap Dry Run (Direct)"
	}
	result := extensions.Table{Title: title, Columns: []string{"Output"}, Rows: [][]string{}, OutputView: true, RepeatOnClose: interactive}
	deadline := time.Now().Add(timeout)
	for batch := range slices.Chunk(targets, 32) {
		run := make([]directTarget, 0, len(batch))
		for _, target := range batch {
			if target.skip != "" {
				appendBootstrapOutput(&result, target.alias+": "+target.skip, cfg.Password)
			} else {
				run = append(run, target)
			}
		}
		if len(run) == 0 {
			continue
		}
		if err := encoder.Encode(map[string]string{"type": "progress", "message": fmt.Sprintf("%s on %d hosts", title, len(run))}); err != nil {
			return extensions.Table{}, err
		}
		results, err := invokeInventoryScript(decoder, encoder, run, script, cfg.Parallelism, deadline, false)
		if err != nil {
			return extensions.Table{}, err
		}
		var fallbacks []directTarget
		var retryIndex []int
		for i, response := range results {
			if response.Error != "" && run[i].canSSH && (dryRun || response.Unsupported) {
				fallbacks = append(fallbacks, run[i])
				retryIndex = append(retryIndex, i)
			}
		}
		if len(fallbacks) > 0 && time.Until(deadline) > 0 {
			viaSSH, err := invokeInventoryScript(decoder, encoder, fallbacks, script, cfg.Parallelism, deadline, true)
			if err != nil {
				return extensions.Table{}, err
			}
			for i, response := range viaSSH {
				index := retryIndex[i]
				if response.Error != "" {
					response.Error = results[index].Error + "; guest SSH: " + response.Error
				}
				results[index] = response
			}
		}
		for i, response := range results {
			status := "ok"
			if response.Error != "" {
				status = "failed"
				result.CommandFailed = true
			} else if !dryRun && slices.Contains(strings.Split(response.Output, "\n"), "changed=1") {
				status = "changed"
			}
			text := fmt.Sprintf("%s [%s] %s", run[i].alias, response.Transport, status)
			if response.Error != "" {
				text += ": " + response.Error
			}
			appendBootstrapOutput(&result, text, cfg.Password)
			appendBootstrapOutput(&result, response.Output, cfg.Password)
		}
		if time.Until(deadline) <= 0 {
			appendBootstrapOutput(&result, "Direct bootstrap timed out.", cfg.Password)
			result.CommandFailed = true
			break
		}
		if result.CommandFailed && cfg.FailFast {
			appendBootstrapOutput(&result, "Stopped after a failed batch.", cfg.Password)
			break
		}
	}
	return result, nil
}

func appendBootstrapOutput(table *extensions.Table, text, password string) {
	if secret := strings.TrimSpace(password); secret != "" {
		text = strings.ReplaceAll(text, secret, "[redacted]")
	}
	for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		if len(table.Rows) >= 9999 {
			if len(table.Rows) == 9999 {
				table.Rows = append(table.Rows, []string{"Bootstrap output truncated."})
			}
			return
		}
		if line != "" {
			table.Rows = append(table.Rows, []string{line})
		}
	}
}

func invokeInventoryScript(decoder *json.Decoder, encoder *json.Encoder, targets []directTarget, script string,
	parallelism int, deadline time.Time, guestSSH bool,
) ([]extensions.InventoryScriptResult, error) {
	if time.Until(deadline) <= 0 {
		return nil, fmt.Errorf("direct bootstrap timed out before the next batch")
	}
	request := extensions.InventoryScriptRequest{
		Script: script, Parallelism: min(16, max(1, parallelism)), TimeoutMS: max(1, time.Until(deadline).Milliseconds()),
		Elevated: true, GuestSSH: guestSSH,
	}
	for _, target := range targets {
		request.Targets = append(request.Targets, target.ref)
	}
	if err := encoder.Encode(map[string]any{
		"type": "host_request", "id": "direct", "operation": extensions.InventoryScriptOperation, "inventory_script": request,
	}); err != nil {
		return nil, err
	}
	var result []extensions.InventoryScriptResult
	if err := readToolkitResponse(decoder, "direct", &result); err != nil {
		return nil, err
	}
	if len(result) != len(targets) {
		return nil, fmt.Errorf("invalid inventory script response")
	}
	return result, nil
}

func directTargets(snapshot *extensions.Inventory, hosts []ansible.InventoryHost, limit string) []directTarget {
	online := make(map[extensions.InventoryTarget]bool, len(snapshot.Nodes))
	for _, node := range snapshot.Nodes {
		online[extensions.InventoryTarget{Profile: node.SourceProfile, Node: node.Name}] = node.Online
	}
	guests := make(map[extensions.InventoryTarget]extensions.Guest, len(snapshot.Guests))
	for _, guest := range snapshot.Guests {
		guests[extensions.InventoryTarget{Profile: guest.SourceProfile, Node: guest.Node, Type: guest.Type, ID: guest.ID}] = guest
	}
	var result []directTarget
	for _, host := range hosts {
		if !matchesDirectLimit(host, limit) {
			continue
		}
		node := extensions.InventoryTarget{Profile: host.Vars["pvetui_source_profile"], Node: host.Vars["pvetui_node"]}
		target := directTarget{alias: host.Alias, ref: node}
		if host.Vars["pvetui_kind"] == "guest" {
			target.ref.Type = host.Vars["pvetui_guest_type"]
			target.ref.ID, _ = strconv.Atoi(host.Vars["pvetui_guest_id"])
			guest := guests[target.ref]
			target.canSSH = guest.IP != ""
			switch {
			case guest.Status != "running":
				target.skip = "guest is not running"
			case target.ref.Type == "lxc" && !online[node]:
				target.skip = "container host is offline"
			}
		} else if !online[node] {
			target.skip = "node is offline"
		}
		result = append(result, target)
	}
	return result
}

func matchesDirectLimit(host ansible.InventoryHost, limit string) bool {
	if limit == "" || strings.EqualFold(limit, "all") {
		return true
	}
	for part := range strings.SplitSeq(limit, ",") {
		token := strings.TrimSpace(part)
		match, _ := path.Match(token, host.Alias)
		if match || token == host.Alias || slices.Contains(host.GroupNames, token) {
			return true
		}
	}
	return false
}
