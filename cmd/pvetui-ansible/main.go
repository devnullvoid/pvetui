// Command pvetui-ansible generates Ansible inventory from a pvetui connection.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/pkg/api"
)

const (
	previewInventory  = "Preview Inventory"
	saveInventory     = "Save Inventory"
	runPing           = "Run Ping"
	runAdhoc          = "Run Ad-Hoc Task"
	runPlaybook       = "Run Playbook"
	generalSettings   = "General Settings"
	bootstrapSettings = "Bootstrap Settings"
	setupGuide        = "SSH Setup Guide"
)

type inventorySettings struct {
	InventorySource   string                         `yaml:"inventory_source"`
	CommunityProxmox  ansible.CommunityProxmoxConfig `yaml:"community_proxmox"`
	InventoryFormat   string                         `yaml:"inventory_format"`
	InventoryStyle    string                         `yaml:"inventory_style"`
	InventoryVars     map[string]string              `yaml:"inventory_vars"`
	DefaultUser       string                         `yaml:"default_user"`
	DefaultPassword   string                         `yaml:"default_password"`
	SSHPrivateKeyFile string                         `yaml:"ssh_private_key_file"`
	DefaultLimitMode  string                         `yaml:"default_limit_mode"`
	AskPass           bool                           `yaml:"ask_pass"`
	AskBecomePass     bool                           `yaml:"ask_become_pass"`
	ExtraArgs         []string                       `yaml:"extra_args"`
	Env               map[string]string              `yaml:"env"`
	Bootstrap         ansible.BootstrapConfig        `yaml:"bootstrap"`
}

func main() {
	if err := report(os.Stdin, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func report(in io.Reader, out io.Writer) error {
	decoder, encoder := json.NewDecoder(in), json.NewEncoder(out)
	var request extensions.Request
	if err := decoder.Decode(&request); err != nil {
		return fmt.Errorf("decode toolkit request: %w", err)
	}
	if request.ProtocolVersion != 1 || request.Action != "toolkit" {
		return fmt.Errorf("unsupported Ansible Toolkit request")
	}
	var input extensions.Input
	if err := json.Unmarshal(request.Input, &input); err != nil {
		return fmt.Errorf("decode toolkit input: %w", err)
	}
	result, err := runToolkit(decoder, encoder, input, request.DataDir)
	if err != nil {
		return encoder.Encode(map[string]string{"type": "error", "message": err.Error()})
	}
	return encoder.Encode(result)
}

func runToolkit(decoder *json.Decoder, encoder *json.Encoder, input extensions.Input, dataDir string) (extensions.Table, error) {
	if input.Inventory == nil {
		return extensions.Table{}, fmt.Errorf("cluster inventory snapshot is required")
	}
	var legacy string
	if err := encoder.Encode(map[string]string{"type": "host_request", "operation": extensions.LegacySettingsOperation, "id": "legacy"}); err != nil {
		return extensions.Table{}, err
	}
	if err := readToolkitResponse(decoder, "legacy", &legacy); err != nil {
		return extensions.Table{}, err
	}
	settings, err := readInventorySettings(dataDir, legacy)
	if err != nil {
		return extensions.Table{}, err
	}
	source := settings.InventorySource
	if override := input.Values["inventory-source"]; override != "" {
		if override != ansible.InventorySourcePvetui && override != ansible.InventorySourceProxmox {
			return extensions.Table{}, fmt.Errorf("inventory source must be pvetui or community_proxmox")
		}
		source = override
	}
	dynamic := ansible.NormalizeInventorySource(source) == ansible.InventorySourceProxmox
	result := extensions.Table{Title: "Ansible Toolkit", Columns: []string{"Output"}, OutputView: true}
	mode := input.Values["mode"]
	path := input.Values["path"]
	interactive := mode == ""
	resumePlaybook := interactive && input.Values["run-options"] != ""
	for {
		if resumePlaybook {
			mode = runPlaybook
			resumePlaybook = false
		} else if interactive {
			mode, err = toolkitPrompt(decoder, encoder, "mode", map[string]any{
				"choices": []string{previewInventory, saveInventory, runPing, runAdhoc, runPlaybook, bootstrapAccess, setupGuide, generalSettings, bootstrapSettings},
				"descriptions": map[string]string{
					previewInventory:  "Render inventory from current nodes and guests",
					saveInventory:     "Write generated inventory to a file",
					runPing:           "Check Ansible connectivity",
					runAdhoc:          "Run an Ansible module against the inventory",
					runPlaybook:       "Execute a playbook on the inventory",
					setupGuide:        "Show commands to prepare key-based SSH access",
					bootstrapAccess:   "Prepare hosts for Ansible directly or using a generated playbook",
					generalSettings:   "Configure inventory and run defaults",
					bootstrapSettings: "Configure access bootstrap defaults",
				},
			})
			if err != nil {
				return extensions.Table{}, err
			}
		}
		result.RepeatOnClose = interactive
		var inventory ansible.InventoryResult
		if dynamic {
			inventory.Source = ansible.InventorySourceProxmox
		} else {
			inventory = renderInventory(input.Inventory, settings)
		}
		switch mode {
		case previewInventory, "preview":
			if path != "" {
				return extensions.Table{}, fmt.Errorf("path is only accepted when saving inventory")
			}
			if dynamic {
				inventory, err = resolveDynamicInventory(decoder, encoder, input.Inventory, settings, true)
				if err != nil {
					return extensions.Table{}, err
				}
				return runWithOutput(decoder, encoder, "Resolve Proxmox Inventory", 2*time.Minute, interactive,
					dynamicSecrets(inventory, settings), func(ctx context.Context, stream ansible.OutputLineHandler) ansible.CommandResult {
						runner := ansible.NewRunner()
						runner.SetEnv(settings.Env)
						return runner.RunInventoryListStream(ctx, inventory, stream)
					})
			}
			result.Title = "Generated Inventory (" + strings.ToUpper(inventory.Format) + ")"
			text := inventory.Text
			if secret := strings.TrimSpace(settings.DefaultPassword); secret != "" {
				text = strings.ReplaceAll(text, secret, "[redacted]")
			}
			for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
				result.Rows = append(result.Rows, []string{line})
			}
		case saveInventory, "save":
			if interactive {
				filename := ansible.DefaultInventoryFilename(inventory)
				destination := dataDir
				if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
					destination = filepath.Join(home, "ansible")
				}
				var values map[string]string
				values, err = promptForm(decoder, encoder, "path", saveInventory, "Save", []extensions.FormField{
					{ID: "path", Label: "Path", Value: filepath.Join(destination, filename)},
				})
				path = values["path"]
				if err != nil {
					return extensions.Table{}, err
				}
				if path == "" {
					continue
				}
			}
			path = strings.TrimSpace(path)
			if path == "" {
				return extensions.Table{}, fmt.Errorf("inventory export requires a file path")
			}
			path, err = filepath.Abs(config.ExpandHomePath(path))
			if err != nil {
				return extensions.Table{}, fmt.Errorf("resolve inventory export path: %w", err)
			}
			if dynamic {
				inventory, err = resolveDynamicInventory(decoder, encoder, input.Inventory, settings, false)
				if err != nil {
					return extensions.Table{}, err
				}
			}
			if err := ansible.SaveInventory(path, inventory.Text); err != nil {
				return extensions.Table{}, err
			}
			result.Rows = [][]string{{"Inventory saved to " + path}}
		case setupGuide, "setup-guide":
			result.Title = setupGuide
			for line := range strings.SplitSeq(strings.TrimSpace(ansible.SetupGuide(inventory)), "\n") {
				result.Rows = append(result.Rows, []string{line})
			}
		case generalSettings:
			saved, err := editSettings(decoder, encoder, dataDir, settings)
			if err != nil {
				return extensions.Table{}, err
			}
			if !saved {
				continue
			}
			result.Rows = [][]string{{"Settings saved."}}
		case bootstrapSettings:
			saved, err := editBootstrapSettings(decoder, encoder, dataDir, settings.Bootstrap)
			if err != nil {
				return extensions.Table{}, err
			}
			if !saved {
				continue
			}
			result.Rows = [][]string{{"Bootstrap settings saved."}}
		case bootstrapAccess, "bootstrap", "bootstrap-direct":
			report, err := runBootstrap(decoder, encoder, input, inventory, settings, interactive, mode == "bootstrap-direct")
			if errors.Is(err, errBack) {
				continue
			}
			return report, err
		case runPing, runAdhoc, runPlaybook, "ping", "adhoc", "playbook":
			report, err := runAutomation(decoder, encoder, input, inventory, settings, mode, interactive)
			if errors.Is(err, errBack) {
				continue
			}
			return report, err
		default:
			return extensions.Table{}, fmt.Errorf("select preview, save, ping, adhoc, playbook, bootstrap, or setup-guide")
		}
		return result, nil
	}
}

func renderInventory(snapshot *extensions.Inventory, settings inventorySettings) ansible.InventoryResult {
	nodes := make([]*api.Node, 0, len(snapshot.Nodes))
	for _, node := range snapshot.Nodes {
		nodes = append(nodes, &api.Node{Name: node.Name, IP: node.IP, Online: node.Online, SourceProfile: node.SourceProfile})
	}
	guests := make([]*api.VM, 0, len(snapshot.Guests))
	for _, guest := range snapshot.Guests {
		guests = append(guests, &api.VM{
			ID: guest.ID, Name: guest.Name, Node: guest.Node, SourceProfile: guest.SourceProfile, Type: guest.Type,
			Status: guest.Status, IP: guest.IP, Tags: guest.Tags, OSType: guest.OSType, Template: guest.Template,
		})
	}
	return ansible.BuildInventoryWithFormat(nodes, guests, inventoryDefaults(snapshot, settings), settings.InventoryFormat)
}

func inventoryDefaults(snapshot *extensions.Inventory, settings inventorySettings) ansible.InventoryDefaults {
	defaults := ansible.InventoryDefaults{
		NodeSSHUser: snapshot.NodeSSHUser, VMSSHUser: snapshot.GuestSSHUser, SSHPrivateKeyFile: settings.SSHPrivateKeyFile,
		DefaultPassword: settings.DefaultPassword, InventoryVars: settings.InventoryVars, Style: settings.InventoryStyle,
	}
	if user := strings.TrimSpace(settings.DefaultUser); user != "" {
		defaults.NodeSSHUser = user
		defaults.VMSSHUser = user
	}
	return defaults
}

func toolkitPrompt(decoder *json.Decoder, encoder *json.Encoder, field string, options map[string]any) (string, error) {
	options["type"] = "host_request"
	options["operation"] = "ui.prompt"
	options["id"] = field
	options["field"] = field
	if err := encoder.Encode(options); err != nil {
		return "", err
	}
	var result string
	err := readToolkitResponse(decoder, field, &result)
	return result, err
}

func readToolkitResponse(decoder *json.Decoder, id string, result any) error {
	var reply struct {
		Type   string          `json:"type"`
		ID     string          `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err := decoder.Decode(&reply); err != nil {
		return err
	}
	if reply.Type != "host_response" || reply.ID != id {
		return fmt.Errorf("unexpected response for %s", id)
	}
	if reply.Error != "" {
		return fmt.Errorf("%s", reply.Error)
	}
	return json.Unmarshal(reply.Result, result)
}
