// Command pvetui-ansible generates Ansible inventory from a pvetui connection.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/ansible"
	"github.com/devnullvoid/pvetui/pkg/api"
	"gopkg.in/yaml.v3"
)

const (
	previewInventory = "Preview Inventory"
	saveInventory    = "Save Inventory"
	runPing          = "Run Ping"
	runAdhoc         = "Run Ad-Hoc Task"
	runPlaybook      = "Run Playbook"
)

type inventorySettings struct {
	InventoryFormat   string            `yaml:"inventory_format"`
	InventoryStyle    string            `yaml:"inventory_style"`
	InventoryVars     map[string]string `yaml:"inventory_vars"`
	DefaultUser       string            `yaml:"default_user"`
	DefaultPassword   string            `yaml:"default_password"`
	SSHPrivateKeyFile string            `yaml:"ssh_private_key_file"`
	DefaultLimitMode  string            `yaml:"default_limit_mode"`
	ExtraArgs         []string          `yaml:"extra_args"`
	Env               map[string]string `yaml:"env"`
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
	settings, err := readInventorySettings(dataDir)
	if err != nil {
		return extensions.Table{}, err
	}
	inventory := renderInventory(input.Inventory, settings)
	result := extensions.Table{Title: "Ansible Toolkit", Columns: []string{"Output"}, OutputView: true}
	mode := input.Values["mode"]
	path := input.Values["path"]
	interactive := mode == ""
	for {
		if interactive {
			mode, err = toolkitPrompt(decoder, encoder, "mode", map[string]any{
				"choices": []string{previewInventory, saveInventory, runPing, runAdhoc, runPlaybook},
				"descriptions": map[string]string{
					previewInventory: "Render inventory from current nodes and guests",
					saveInventory:    "Write generated inventory to a file",
					runPing:          "Check Ansible connectivity",
					runAdhoc:         "Run an Ansible module against the inventory",
					runPlaybook:      "Execute a playbook on the inventory",
				},
			})
			if err != nil {
				return extensions.Table{}, err
			}
		}
		result.RepeatOnClose = interactive
		switch mode {
		case previewInventory, "preview":
			if path != "" {
				return extensions.Table{}, fmt.Errorf("path is only accepted when saving inventory")
			}
			result.Title = "Generated Inventory (" + strings.ToUpper(inventory.Format) + ")"
			for line := range strings.SplitSeq(strings.TrimSuffix(inventory.Text, "\n"), "\n") {
				result.Rows = append(result.Rows, []string{line})
			}
		case saveInventory, "save":
			if interactive {
				extension := ".ini"
				if inventory.Format == ansible.InventoryFormatYAML {
					extension = ".yml"
				}
				path, err = toolkitPrompt(decoder, encoder, "path", map[string]any{
					"selected": filepath.Join(dataDir, "pvetui-inventory"+extension),
				})
				if err != nil {
					return extensions.Table{}, err
				}
			}
			path = strings.TrimSpace(path)
			if !filepath.IsAbs(path) {
				return extensions.Table{}, fmt.Errorf("inventory export requires an absolute file path")
			}
			if err := ansible.SaveInventory(path, inventory.Text); err != nil {
				return extensions.Table{}, err
			}
			result.Rows = [][]string{{"Inventory saved to " + path}}
		case runPing, runAdhoc, runPlaybook, "ping", "adhoc", "playbook":

			report, err := runAutomation(decoder, encoder, input, inventory, settings, mode, interactive)
			if errors.Is(err, errBack) {
				continue
			}
			return report, err
		default:
			return extensions.Table{}, fmt.Errorf("select preview, save, ping, adhoc, or playbook")
		}
		return result, nil
	}
}

func readInventorySettings(dir string) (inventorySettings, error) {
	settings := inventorySettings{InventoryFormat: ansible.InventoryFormatYAML}
	if !filepath.IsAbs(dir) {
		return settings, fmt.Errorf("plugin data directory must be absolute")
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.yml")) // #nosec G304 -- Fixed file in this plugin's data directory.
	if os.IsNotExist(err) {
		return settings, nil
	}
	if err != nil {
		return settings, fmt.Errorf("read inventory settings: %w", err)
	}
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return settings, fmt.Errorf("invalid inventory settings")
	}
	return settings, nil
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
	defaults := ansible.InventoryDefaults{
		NodeSSHUser: snapshot.NodeSSHUser, VMSSHUser: snapshot.GuestSSHUser, SSHPrivateKeyFile: settings.SSHPrivateKeyFile,
		DefaultPassword: settings.DefaultPassword, InventoryVars: settings.InventoryVars, Style: settings.InventoryStyle,
	}
	if user := strings.TrimSpace(settings.DefaultUser); user != "" {
		defaults.NodeSSHUser = user
		defaults.VMSSHUser = user
	}
	return ansible.BuildInventoryWithFormat(nodes, guests, defaults, settings.InventoryFormat)
}

func toolkitPrompt(decoder *json.Decoder, encoder *json.Encoder, field string, options map[string]any) (string, error) {
	options["type"] = "host_request"
	options["operation"] = "ui.prompt"
	options["id"] = field
	options["field"] = field
	if err := encoder.Encode(options); err != nil {
		return "", err
	}
	var reply struct {
		Type   string `json:"type"`
		ID     string `json:"id"`
		Result string `json:"result"`
		Error  string `json:"error"`
	}
	if err := decoder.Decode(&reply); err != nil {
		return "", err
	}
	if reply.Type != "host_response" || reply.ID != field {
		return "", fmt.Errorf("unexpected response for %s", field)
	}
	if reply.Error != "" {
		return "", fmt.Errorf("%s", reply.Error)
	}
	return reply.Result, nil
}
