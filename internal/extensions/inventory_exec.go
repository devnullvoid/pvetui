package extensions

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/devnullvoid/pvetui/internal/ssh"
	"github.com/devnullvoid/pvetui/pkg/api"
)

// InventoryScriptOperation runs shell input on resources in the action's inventory.
const InventoryScriptOperation = "inventory.script"

// InventoryTarget identifies a snapshot resource. A node has no guest type or ID.
type InventoryTarget struct {
	Profile string `json:"source_profile,omitempty"`
	Node    string `json:"node"`
	Type    string `json:"guest_type,omitempty"`
	ID      int    `json:"guest_id,omitempty"`
}

// InventoryScriptRequest runs a shared script with bounded parallelism.
type InventoryScriptRequest struct {
	Targets     []InventoryTarget `json:"targets"`
	Script      string            `json:"script"`
	Parallelism int               `json:"parallelism"`
	TimeoutMS   int64             `json:"timeout_ms"`
	Elevated    bool              `json:"elevated,omitempty"`
	GuestSSH    bool              `json:"guest_ssh,omitempty"`
}

// InventoryScriptResult describes the outcome for one requested target.
type InventoryScriptResult struct {
	Transport   string `json:"transport,omitempty"`
	Output      string `json:"output,omitempty"`
	Error       string `json:"error,omitempty"`
	Unsupported bool   `json:"unsupported,omitempty"`
}

type resolvedInventoryTarget struct {
	node  Node
	guest *Guest
}

func runInventoryScript(ctx context.Context, inventory *Inventory, host CommandHost, request InventoryScriptRequest) ([]InventoryScriptResult, error) {
	if inventory == nil || host.Config == nil {
		return nil, fmt.Errorf("inventory execution is unavailable")
	}
	if len(request.Targets) == 0 || len(request.Targets) > 32 || request.Parallelism < 1 || request.Parallelism > 16 {
		return nil, fmt.Errorf("inventory execution requires 1 to 32 targets and parallelism between 1 and 16")
	}
	if strings.TrimSpace(request.Script) == "" || len(request.Script) > 64<<10 || strings.ContainsRune(request.Script, 0) {
		return nil, fmt.Errorf("invalid inventory script")
	}
	if request.TimeoutMS <= 0 || request.TimeoutMS > (30*time.Minute).Milliseconds() {
		return nil, fmt.Errorf("inventory execution timeout must be between 1ms and 30 minutes")
	}
	resolved := make([]resolvedInventoryTarget, len(request.Targets))
	seen := make(map[InventoryTarget]bool, len(request.Targets))
	for i, target := range request.Targets {
		if seen[target] {
			return nil, fmt.Errorf("duplicate inventory execution target")
		}
		seen[target] = true
		value, err := resolveInventoryTarget(inventory, target, request.GuestSSH)
		if err != nil {
			return nil, err
		}
		resolved[i] = value
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(request.TimeoutMS)*time.Millisecond)
	defer cancel()
	results := make([]InventoryScriptResult, len(resolved))
	jobs := make(chan int, len(resolved))
	for i := range resolved {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(request.Parallelism, len(resolved)) {
		workers.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					results[i].Error = ctx.Err().Error()
					continue
				}
				results[i] = executeInventoryScript(ctx, resolved[i], host, request)
			}
		})
	}
	workers.Wait()
	return results, nil
}

func resolveInventoryTarget(inventory *Inventory, target InventoryTarget, guestSSH bool) (resolvedInventoryTarget, error) {
	result := resolvedInventoryTarget{}
	if target.Node == "" || target.Node == "." || target.Node == ".." || strings.ContainsAny(target.Node, "/\\?#%\x00\r\n") {
		return result, fmt.Errorf("invalid inventory node name")
	}
	if target.Type != "" {
		if target.ID <= 0 || target.Type != api.VMTypeLXC && target.Type != api.VMTypeQemu {
			return result, fmt.Errorf("invalid inventory guest reference")
		}
		match := func(guest Guest) bool {
			return guest.SourceProfile == target.Profile && guest.Node == target.Node && guest.Type == target.Type && guest.ID == target.ID
		}
		if i := slices.IndexFunc(inventory.Guests, match); i >= 0 {
			guest := inventory.Guests[i]
			if guest.Template || guest.Status != api.VMStatusRunning || slices.ContainsFunc(inventory.Guests[i+1:], match) {
				return result, fmt.Errorf("inventory guest must be unique, running, and eligible for execution")
			}
			result.guest = &guest
		} else {
			return result, fmt.Errorf("guest was not in the action inventory")
		}
		if target.Type == api.VMTypeQemu || guestSSH {
			return result, nil
		}
	} else if target.ID != 0 || guestSSH {
		return result, fmt.Errorf("invalid node script target")
	}
	match := func(node Node) bool { return node.SourceProfile == target.Profile && node.Name == target.Node }
	if i := slices.IndexFunc(inventory.Nodes, match); i >= 0 {
		node := inventory.Nodes[i]
		if !node.Online || slices.ContainsFunc(inventory.Nodes[i+1:], match) {
			return result, fmt.Errorf("inventory node must be unique and online")
		}
		result.node = node
		return result, nil
	}
	return result, fmt.Errorf("node was not in the action inventory")
}

func executeInventoryScript(ctx context.Context, target resolvedInventoryTarget, host CommandHost, request InventoryScriptRequest) InventoryScriptResult {
	ctx, cancel := context.WithTimeout(ctx, api.DefaultAPITimeout)
	defer cancel()
	guest := target.guest
	if guest != nil && guest.Type == api.VMTypeQemu && !request.GuestSSH {
		return runAgentScript(ctx, guest, host, request.Script)
	}
	profile := target.node.SourceProfile
	if guest != nil {
		profile = guest.SourceProfile
	}
	settings := host.Config.ResolveSSHSettings(profile)
	user, key := settings.SSHUser, settings.SSHKeyfile
	address, command, transport := target.node.IP, "sh -s", "ssh"
	if address == "" {
		address = target.node.Name
	}
	switch {
	case request.GuestSSH:
		address = guest.IP
		if address == "" {
			return InventoryScriptResult{Error: "guest SSH requires an address from inventory"}
		}
		if settings.VMSSHUser != "" {
			user = settings.VMSSHUser
		}
		key = settings.VMSSHKeyfile
	case guest != nil:
		command = "pct exec " + strconv.Itoa(guest.ID) + " -- sh -s"
		transport = "pct-exec"
	}
	if user == "" {
		user = inventorySSHUser(host.Config, profile)
	}
	if user != "root" && (request.Elevated || transport == "pct-exec") {
		command = "sudo -n " + command
	}
	jump := settings.SSHJumpHost
	client := ssh.NewCommandClient(ssh.SSHClientConfig{
		Username: user, KeyPath: key, Timeout: api.DefaultAPITimeout,
		JumpHost: ssh.JumpHostConfig{Addr: jump.Addr, User: jump.User, KeyPath: jump.Keyfile, Port: jump.Port},
	})
	output, err := client.ExecuteScript(ctx, address, command, request.Script)
	result := InventoryScriptResult{Transport: transport, Output: output}
	if err != nil {
		result.Error = err.Error()
	}
	return result
}

func runAgentScript(ctx context.Context, guest *Guest, host CommandHost, script string) InventoryScriptResult {
	result := InventoryScriptResult{Transport: "guest-agent"}
	client := host.Client
	if host.ProfileClient != nil {
		var err error
		client, err = host.ProfileClient(guest.SourceProfile)
		if err != nil {
			result.Error = err.Error()
			return result
		}
	}
	if client == nil {
		result.Error = "guest agent API connection unavailable"
		return result
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if client.GuestAgentStatus(probeCtx, guest.Node, guest.ID, true) != "running" {
		result.Error, result.Unsupported = "guest agent is unavailable", true
		return result
	}
	vm := &api.VM{ID: guest.ID, Node: guest.Node, Type: guest.Type, Status: guest.Status, AgentEnabled: true, AgentRunning: true}
	output, stderr, code, err := client.ExecuteGuestAgentCommand(ctx, vm, []string{"/bin/sh", "-c", script}, api.DefaultAPITimeout)
	if stderr != "" {
		output += "\n" + stderr
	}
	result.Output = output[:min(len(output), 16<<10)]
	switch {
	case err != nil:
		// An API error can echo command arguments, including script contents.
		result.Error = "guest agent execution did not complete"
	case code != 0:
		result.Error = fmt.Sprintf("guest agent command exited with code %d", code)
	}
	return result
}
