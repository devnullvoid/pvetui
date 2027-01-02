// Package extensions defines the on-disk contract for independently installed pvetui plugins.
package extensions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const maxManifestBytes = 64 << 10

var legacySecretPath = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z_][A-Za-z0-9_-]*)*$`)

var profileSettingKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// Manifest declares the actions offered by an installed plugin package.
type Manifest struct {
	ProtocolVersion int               `json:"protocol_version"`
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	StackInstallers map[string]string `json:"stack_installers,omitempty"`
	CLI             *CLIRegistration  `json:"cli,omitempty"`
	Actions         []Action          `json:"actions"`
}

// Action declares a named operation and the target required to run it.
type Action struct {
	ID                   string   `json:"id"`
	Label                string   `json:"label"`
	Scope                string   `json:"scope"`
	LegacySettingSecrets []string `json:"legacy_setting_secrets,omitempty"`
	LegacyProfileKey     string   `json:"legacy_profile_key,omitempty"`
	Profiles             bool     `json:"profiles,omitempty"`
	StructuredResult     bool     `json:"structured_result,omitempty"`
	GuestType            string   `json:"guest_type,omitempty"`
	Shortcut             string   `json:"shortcut,omitempty"`
	LocalTools           bool     `json:"local_tools,omitempty"`
	ClusterInventory     bool     `json:"cluster_inventory,omitempty"`
	NodeGuests           bool     `json:"node_guests,omitempty"`
	GuestAgentStatus     bool     `json:"guest_agent_status,omitempty"`
	Fields               []Field  `json:"fields,omitempty"`
	HostOperations       []string `json:"host_operations,omitempty"`
}

// Field declares a text value accepted by an action.
type Field struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	Required    bool         `json:"required,omitempty"`
	SubmitLabel string       `json:"-"`
	Form        *[]FormField `json:"-"`
	Selected    string       `json:"-"`
	Preview     string       `json:"-"`
	Filter      bool         `json:"-"`
	CLIOnly     bool         `json:"cli_only,omitempty"`
}

// MenuShortcut returns the optional validated ASCII menu shortcut.
func (a Action) MenuShortcut() rune {
	if len(a.Shortcut) != 1 {
		return 0
	}
	return rune(a.Shortcut[0])
}

const promptOperation = "ui.prompt"

// LegacySettingsOperation reads the requesting package's saved migration settings.
const LegacySettingsOperation = "settings.legacy"

// FormField describes one control in an interactive form.
type FormField struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Value     string   `json:"value"`
	Choices   []string `json:"choices,omitempty"`
	Password  bool     `json:"password,omitempty"`
	Multiline bool     `json:"multiline,omitempty"`
	Checkbox  bool     `json:"checkbox,omitempty"`
	// FillField names a text field to update with FillValues on selection.
	FillField    string            `json:"fill_field,omitempty"`
	FillValues   map[string]string `json:"fill_values,omitempty"`
	SubmitChoice string            `json:"submit_choice,omitempty"`
}

// TargetTerminalOperation opens a terminal for a command on the resolved target.
const TargetTerminalOperation = "target.terminal"

// PromptsForValues reports whether the action can ask for its declared fields during execution.
func (a Action) PromptsForValues() bool {
	return slices.Contains(a.HostOperations, promptOperation)
}

// NeedsNodeGuests reports whether the action requests scoped node inventory.
func (a Action) NeedsNodeGuests() bool {
	return a.NodeGuests || slices.Contains(a.HostOperations, "node.guests")
}

// ValidateValues checks action inputs before they are sent to an executable.
func (a Action) ValidateValues(values map[string]string) error {
	for _, field := range a.Fields {
		if field.Required && values[field.ID] == "" {
			return fmt.Errorf("input %q is required", field.ID)
		}
	}
	for id, value := range values {
		if !slices.ContainsFunc(a.Fields, func(field Field) bool { return field.ID == id }) || len(value) > 4096 {
			return fmt.Errorf("invalid value for input %q", id)
		}
	}
	return nil
}

// ReadManifest loads and validates manifest.json from a plugin directory.
// The directory basename must match the manifest ID.
func ReadManifest(dir string) (Manifest, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Manifest{}, fmt.Errorf("open plugin directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	info, err := root.Lstat("manifest.json")
	if err != nil {
		return Manifest{}, fmt.Errorf("inspect plugin manifest: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Manifest{}, fmt.Errorf("plugin manifest must be a regular file")
	}

	file, err := root.Open("manifest.json")
	if err != nil {
		return Manifest{}, fmt.Errorf("open plugin manifest: %w", err)
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil {
		return Manifest{}, fmt.Errorf("read plugin manifest: %w", err)
	}
	if len(data) > maxManifestBytes {
		return Manifest{}, fmt.Errorf("plugin manifest exceeds %d bytes", maxManifestBytes)
	}

	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode plugin manifest: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return Manifest{}, fmt.Errorf("unexpected data after plugin manifest")
	}
	if manifest.ProtocolVersion != 1 {
		return Manifest{}, fmt.Errorf("unsupported plugin protocol version %d", manifest.ProtocolVersion)
	}
	if !identifier.MatchString(manifest.ID) || manifest.ID != filepath.Base(dir) || manifest.Name == "" || len(manifest.Actions) == 0 {
		return Manifest{}, fmt.Errorf("plugin manifest requires a matching directory ID, name, and actions")
	}

	seen := make(map[string]bool, len(manifest.Actions))
	for _, action := range manifest.Actions {
		if !identifier.MatchString(action.ID) || action.Label == "" || seen[action.ID] {
			return Manifest{}, fmt.Errorf("plugin actions require unique IDs and labels")
		}
		switch action.Scope {
		case "global", "node", "guest":
		default:
			return Manifest{}, fmt.Errorf("unsupported scope for plugin action %q", action.ID)
		}
		if action.GuestType != "" && (action.Scope != "guest" || action.GuestType != "lxc" && action.GuestType != "qemu") {
			return Manifest{}, fmt.Errorf("invalid guest_type for action %q", action.ID)
		}
		if action.Shortcut != "" {
			key := action.MenuShortcut()
			if !(key >= 'A' && key <= 'Z' || key >= 'a' && key <= 'z' && key != 'h') {
				return Manifest{}, fmt.Errorf("invalid menu shortcut for action %q", action.ID)
			}
		}
		if action.LegacyProfileKey != "" && !profileSettingKey.MatchString(action.LegacyProfileKey) {
			return Manifest{}, fmt.Errorf("invalid legacy profile key for action %q", action.ID)
		}
		if action.ClusterInventory && (action.Scope != "global" || action.StructuredResult) {
			return Manifest{}, fmt.Errorf("cluster_inventory requires a global table action")
		}
		if action.NeedsNodeGuests() && action.Scope != "node" {
			return Manifest{}, fmt.Errorf("node_guests requires node scope for action %q", action.ID)
		}
		if action.GuestAgentStatus && !action.NeedsNodeGuests() {
			return Manifest{}, fmt.Errorf("guest_agent_status requires node guest inventory")
		}
		if len(action.LegacySettingSecrets) != 0 && (!slices.Contains(action.HostOperations, LegacySettingsOperation) ||
			len(action.LegacySettingSecrets) > 32 || slices.ContainsFunc(action.LegacySettingSecrets, func(key string) bool {
			return len(key) > 128 || !legacySecretPath.MatchString(key)
		})) {
			return Manifest{}, fmt.Errorf("invalid legacy setting secret paths for action %q", action.ID)
		}
		for _, operation := range action.HostOperations {
			if operation == LegacySettingsOperation {
				if action.StructuredResult {
					return Manifest{}, fmt.Errorf("settings.legacy requires a table action")
				}
				continue
			}
			if operation == targetExecOperation && action.Scope == "global" {
				return Manifest{}, fmt.Errorf("%s requires node or guest scope", operation)
			}
			if operation == InventoryScriptOperation {
				if !action.ClusterInventory || !action.LocalTools {
					return Manifest{}, fmt.Errorf("inventory.script requires cluster_inventory and local_tools")
				}
				continue
			}
			if operation == LocalTerminalOperation {
				if !action.LocalTools || action.StructuredResult {
					return Manifest{}, fmt.Errorf("local.terminal requires a table action with local_tools")
				}
				continue
			}
			if operation == ProfileConnectionOperation {
				if action.Scope != "global" || !action.LocalTools || action.StructuredResult {
					return Manifest{}, fmt.Errorf("profile.connection requires a global table action with local_tools")
				}
				continue
			}
			if operation == CLISSHOperation {
				if action.Scope != "global" || !action.StructuredResult {
					return Manifest{}, fmt.Errorf("invalid action for %s", operation)
				}
				continue
			}

			if operation == TargetTerminalOperation {
				if action.Scope != "node" && (action.Scope != "guest" || action.GuestType != "lxc") {
					return Manifest{}, fmt.Errorf("invalid scope or package for %s", operation)
				}
				continue
			}
			if operation == SettingsProtectOperation || operation == SettingsUnprotectOperation {
				if action.StructuredResult {
					return Manifest{}, fmt.Errorf("%s requires a table action", operation)
				}
				continue
			}
			if isSharedHostServiceOperation(operation) {
				continue
			}

			if operation != "node.guests" && operation != targetExecOperation && operation != promptOperation {
				return Manifest{}, fmt.Errorf("unsupported host operation %q", operation)
			}
		}
		if len(action.Fields) > 20 {
			return Manifest{}, fmt.Errorf("too many action inputs")
		}
		fields := make(map[string]bool, len(action.Fields))
		for _, field := range action.Fields {
			if !identifier.MatchString(field.ID) || field.Label == "" || fields[field.ID] || field.Required && field.CLIOnly {
				return Manifest{}, fmt.Errorf("action inputs require unique IDs and labels")
			}
			fields[field.ID] = true
		}
		seen[action.ID] = true
	}

	for source, id := range manifest.StackInstallers {
		action, err := manifest.FindAction(id)
		if source != "community_script" || err != nil || action.Scope != "global" || !action.StructuredResult ||
			slices.ContainsFunc(action.HostOperations, func(operation string) bool { return !isSharedHostServiceOperation(operation) }) {
			return Manifest{}, fmt.Errorf("invalid stack installer declaration for %q", source)
		}
	}
	if err := manifest.validateCLI(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// PackageDir returns the installation path after validating the package ID.
func PackageDir(id string) (string, error) {
	if !identifier.MatchString(id) {
		return "", fmt.Errorf("invalid plugin ID %q", id)
	}
	return filepath.Join(Directory(), id), nil
}

// Enabled reports whether the package was explicitly enabled.
func Enabled(ids []string, id string) bool {
	return slices.Contains(ids, id)
}

// FindAction returns the action advertised under id.
func (m Manifest) FindAction(id string) (Action, error) {
	for _, action := range m.Actions {
		if action.ID == id {
			return action, nil
		}
	}
	return Action{}, fmt.Errorf("plugin %q has no action %q", m.ID, id)
}
