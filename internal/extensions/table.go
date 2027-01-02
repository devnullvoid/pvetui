package extensions

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/devnullvoid/pvetui/internal/display"
	"github.com/devnullvoid/pvetui/pkg/api"
)

// Input describes the resolved target and any inventory requested by the action.
type Input struct {
	Inventory      *Inventory        `json:"inventory,omitempty"`
	Values         map[string]string `json:"values,omitempty"`
	SSHUser        string            `json:"ssh_user,omitempty"`
	LegacyProfiles map[string]string `json:"legacy_profiles,omitempty"`
	Profiles       []string          `json:"profiles,omitempty"`
	SourceProfile  string            `json:"source_profile,omitempty"`
	Node           string            `json:"node,omitempty"`
	Guest          *Guest            `json:"guest,omitempty"`
	Guests         []Guest           `json:"guests,omitempty"`
}

// Guest is the read-only inventory projection exposed to plugins.
type Guest struct {
	Node          string  `json:"node,omitempty"`
	SourceProfile string  `json:"source_profile,omitempty"`
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	Status        string  `json:"status"`
	Template      bool    `json:"template,omitempty"`
	CPU           float64 `json:"cpu,omitempty"`
	Mem           int64   `json:"mem,omitempty"`
	MaxMem        int64   `json:"max_mem,omitempty"`
	Uptime        int64   `json:"uptime,omitempty"`
	IP            string  `json:"ip,omitempty"`
	Tags          string  `json:"tags,omitempty"`
	OSType        string  `json:"os_type,omitempty"`
	AgentStatus   string  `json:"agent_status,omitempty"`
}

// Table is a plugin-defined title, column headers and rows of plain text.
type Table struct {
	Title         string            `json:"title,omitempty"`
	Columns       []string          `json:"columns"`
	Rows          [][]string        `json:"rows"`
	RowGuests     []*GuestRef       `json:"row_guests,omitempty"`
	ColumnStyles  []string          `json:"column_styles,omitempty"`
	Toggle        *TableToggle      `json:"toggle,omitempty"`
	SortKeys      []TableSort       `json:"sort_keys,omitempty"`
	TotalColumns  []int             `json:"total_columns,omitempty"`
	OutputView    bool              `json:"output_view,omitempty"`
	CommandFailed bool              `json:"failed,omitempty"`
	Save          *ActionCall       `json:"save,omitempty"`
	SaveResult    func() error      `json:"-"`
	RepeatOnClose bool              `json:"repeat_on_close,omitempty"`
	RepeatFields  []string          `json:"repeat_fields,omitempty"`
	RepeatInput   map[string]string `json:"-"`
}

// TableSort binds a report column to a dedicated TUI sort key.
type TableSort struct {
	Column     int    `json:"column"`
	Key        string `json:"key"`
	Descending bool   `json:"descending,omitempty"`
	Default    bool   `json:"default,omitempty"`
}

// CellText formats a raw table value for display while preserving its sort value.
func (table Table) CellText(column int, value string) string {
	switch table.ColumnStyle(column) {
	case "uptime":
		seconds, _ := strconv.ParseInt(value, 10, 64)
		return display.FormatUptime(seconds)
	case "memory":
		used, total := MemoryBytes(value)
		if total == 0 {
			return display.FormatBytes(used)
		}
		return fmt.Sprintf("%s / %s (%.0f%%)", display.FormatBytes(used), display.FormatBytes(total), MemoryPercent(value))
	}
	return PlainText(value)
}

// ColumnStyle returns the declared style or the default style.
func (table Table) ColumnStyle(column int) string {
	if column >= 0 && column < len(table.ColumnStyles) {
		return table.ColumnStyles[column]
	}
	return ""
}

// MemoryBytes reads the used and total bytes in a memory cell.
func MemoryBytes(value string) (int64, int64) {
	used, total, _ := strings.Cut(value, "/")
	u, _ := strconv.ParseInt(used, 10, 64)
	t, _ := strconv.ParseInt(total, 10, 64)
	return u, t
}

// MemoryPercent computes the sortable utilization of a memory cell.
func MemoryPercent(value string) float64 {
	used, total := MemoryBytes(value)
	if total <= 0 {
		return 0
	}
	return 100 * float64(used) / float64(total)
}

// TableToggle configures a local exact-match filter for one column.
type TableToggle struct {
	Column    int    `json:"column"`
	Value     string `json:"value"`
	Label     string `json:"label"`
	DefaultOn bool   `json:"default_on,omitempty"`
}

// GuestRef identifies a guest within the action target's inventory snapshot.
type GuestRef struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
}

// TargetInput projects host inventory without exposing API clients or credentials.
func TargetInput(profile string, node *api.Node, guest *api.VM, action Action) Input {
	input := Input{SourceProfile: profile}
	if node != nil {
		input.Node = node.Name
		if node.SourceProfile != "" {
			input.SourceProfile = node.SourceProfile
		}
		if action.NeedsNodeGuests() {
			for _, vm := range node.VMs {
				if vm != nil && vm.SourceProfile == node.SourceProfile {
					input.Guests = append(input.Guests, projectGuest(vm))
				}
			}
		}
	}
	if guest != nil {
		projected := projectGuest(guest)
		input.Guest = &projected
		input.Node = guest.Node
		if guest.SourceProfile != "" {
			input.SourceProfile = guest.SourceProfile
		}
	}
	return input
}

func projectGuest(vm *api.VM) Guest {
	return Guest{Node: vm.Node, SourceProfile: vm.SourceProfile, ID: vm.ID, Name: vm.Name, Type: vm.Type, Status: vm.Status, Template: vm.Template, CPU: vm.CPU, Mem: vm.Mem, MaxMem: vm.MaxMem, Uptime: vm.Uptime, IP: vm.IP, Tags: vm.Tags, OSType: vm.OSType}
}

// ReadGuestAgentStatuses augments a node snapshot through its resolved host client.
func (input *Input) ReadGuestAgentStatuses(ctx context.Context, client *api.Client, action Action) {
	if !action.GuestAgentStatus || client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for i := range input.Guests {
		guest := &input.Guests[i]
		if guest.Type != api.VMTypeQemu || guest.Template || ctx.Err() != nil {
			continue
		}
		probe, done := context.WithTimeout(ctx, 2*time.Second)
		guest.AgentStatus = client.GuestAgentStatus(probe, input.Node, guest.ID, guest.Status == api.VMStatusRunning)
		done()
	}
}

// PromptChoice holds a selectable value and its optional explanation.
type PromptChoice struct {
	Value       string
	Label       string
	Description string
	Shortcut    rune
	Delete      func() error
}

// PromptFunc collects one manifest-declared field from an interactive user.
type PromptFunc func(context.Context, Field, []PromptChoice, bool) (string, error)

// RunTable runs a plugin action and checks the table before either UI renders it.
func RunTable(ctx context.Context, dir string, action Action, input Input, progress func(string), commandHost CommandHost, prompt PromptFunc) (Table, error) {
	if prompt == nil || !action.PromptsForValues() {
		if err := action.ValidateValues(input.Values); err != nil {
			return Table{}, err
		}
	}
	wire := input
	if !action.ClusterInventory {
		wire.Inventory = nil
	}
	if !action.NodeGuests {
		wire.Guests = nil
	}
	input.Values = maps.Clone(input.Values)
	if input.Values == nil {
		input.Values = make(map[string]string)
	}
	commandRequested := false
	commandFailed := false
	host := func(ctx context.Context, event pluginEvent) (any, error) {
		operation := event.Operation
		if !slices.Contains(action.HostOperations, operation) {
			return nil, fmt.Errorf("host operation not granted")
		}
		if value, handled, err := runHostService(dir, action, event); handled {
			return value, err
		}
		if operation == LegacySettingsOperation {
			if commandHost.Config == nil {
				return nil, fmt.Errorf("legacy plugin settings are unavailable")
			}
			packageDir, err := filepath.Abs(dir)
			if err != nil {
				return nil, fmt.Errorf("resolve plugin data directory: %w", err)
			}
			return commandHost.Config.ImportLegacyPluginSettings(pluginDataDir(packageDir), action.LegacySettingSecrets)
		}
		if operation == ProfileConnectionOperation {
			return profileConnection(commandHost.Config, event.IncludeCredentials)
		}
		if operation == promptOperation {
			if prompt == nil {
				return nil, fmt.Errorf("interactive input unavailable; use --set")
			}
			return promptValue(ctx, dir, action, &input, event, prompt)
		}
		if operation == InventoryScriptOperation {
			if event.InventoryScript == nil {
				return nil, fmt.Errorf("missing inventory script request")
			}
			return runInventoryScript(ctx, wire.Inventory, commandHost, *event.InventoryScript)
		}
		if operation == LocalTerminalOperation {
			if commandHost.LocalTerminal == nil || event.LocalTerminal == nil {
				return nil, fmt.Errorf("interactive local execution is unavailable")
			}
			if commandRequested {
				return nil, fmt.Errorf("command execution is limited to one request per action")
			}
			if err := event.LocalTerminal.validate(); err != nil {
				return nil, err
			}
			commandRequested = true
			result, err := commandHost.LocalTerminal(ctx, *event.LocalTerminal)
			commandFailed = err != nil || result.ExitCode != 0
			return result, err
		}
		if operation == TargetTerminalOperation {
			if commandHost.Terminal == nil {
				return nil, fmt.Errorf("interactive target execution is unavailable")
			}
			if commandRequested {
				return nil, fmt.Errorf("command execution is limited to one request per action")
			}
			commandRequested = true
			if err := commandHost.Terminal(ctx, event.Command); err != nil {
				return nil, err
			}
			return true, nil
		}
		if operation == targetExecOperation {
			if commandRequested {
				return nil, fmt.Errorf("command execution is limited to one request per action")
			}
			commandRequested = true
			rows, err := runTargetCommand(ctx, input, action.Scope, commandHost, event.Command)
			if err == nil {
				commandFailed = !slices.Equal(rows[2], []string{"Exit code", "0"}) ||
					slices.ContainsFunc(rows, func(row []string) bool { return row[0] == "Error" })
			}
			return rows, err
		}
		if operation != "node.guests" || action.Scope != "node" {
			return nil, fmt.Errorf("host operation unavailable")
		}
		guests := input.Guests
		if guests == nil {
			guests = []Guest{}
		}
		return guests, nil
	}
	var table Table
	if err := run(ctx, dir, action, wire, &table, progress, host); err != nil {
		return Table{}, err
	}
	if err := table.validate(); err != nil {
		return Table{}, err
	}
	if err := table.validateGuestRefs(input); err != nil {
		return Table{}, err
	}
	if table.Save != nil && table.OutputView && prompt != nil && !commandFailed {
		manifest, err := ReadManifest(dir)
		if err != nil {
			return Table{}, err
		}
		save, err := table.Save.bind(context.WithoutCancel(ctx), dir, manifest)
		if err != nil {
			return Table{}, err
		}
		table.SaveResult = save
	}
	if table.RepeatOnClose && prompt != nil && len(table.RepeatFields) != 0 {
		table.RepeatInput = make(map[string]string)
		for _, field := range action.Fields {
			if value, ok := input.Values[field.ID]; ok && slices.Contains(table.RepeatFields, field.ID) {
				table.RepeatInput[field.ID] = value
			}
		}
	}
	table.CommandFailed = table.CommandFailed || commandFailed
	return table, nil
}

func promptValue(ctx context.Context, dir string, action Action, input *Input, event pluginEvent, prompt PromptFunc) (string, error) {
	index := slices.IndexFunc(action.Fields, func(field Field) bool { return field.ID == event.Field && !field.CLIOnly })
	if index < 0 {
		return "", fmt.Errorf("prompt field is not declared")
	}
	field := action.Fields[index]
	choices := event.Choices
	field.Selected = event.Selected
	if event.Title != "" && len(event.Title) <= 128 {
		field.Label = PlainText(event.Title)
	}
	if len(event.Form) != 0 {
		if len(choices) != 0 || event.Preview != "" || len(event.Form) > 20 {
			return "", fmt.Errorf("invalid prompt form")
		}
		seen := make(map[string]bool)
		for _, item := range event.Form {
			if !identifier.MatchString(item.ID) || seen[item.ID] || item.Label == "" || len(item.Label) > 128 || len(item.Value) > 4096 || len(item.Choices) > 32 ||
				(item.Password || item.Multiline || item.Checkbox) && len(item.Choices) != 0 || item.Password && (item.Multiline || item.Value != "") ||
				item.Checkbox && (item.Password || item.Multiline || item.Value != "true" && item.Value != "false") ||
				item.SubmitChoice != "" && !slices.Contains(item.Choices, item.SubmitChoice) {
				return "", fmt.Errorf("invalid prompt form field")
			}
			seen[item.ID] = true
			for _, choice := range item.Choices {
				if len(choice) > 128 || PlainText(choice) != choice {
					return "", fmt.Errorf("invalid prompt form choice")
				}
			}
			if len(item.Choices) != 0 && !slices.Contains(item.Choices, item.Value) {
				return "", fmt.Errorf("invalid initial prompt form choice")
			}
			if item.FillField != "" || len(item.FillValues) != 0 {
				if !slices.ContainsFunc(event.Form, func(target FormField) bool {
					return target.ID == item.FillField && len(target.Choices) == 0 && !target.Password && !target.Multiline && !target.Checkbox
				}) || len(item.FillValues) == 0 || len(item.FillValues) > len(item.Choices) {
					return "", fmt.Errorf("invalid prompt form fill field")
				}
				for choice, value := range item.FillValues {
					if !slices.Contains(item.Choices, choice) || len(value) > 4096 || PlainText(value) != value {
						return "", fmt.Errorf("invalid prompt form fill value")
					}
				}
			}
		}
		field.Form = &event.Form
		if len(event.SubmitLabel) <= 32 {
			field.SubmitLabel = PlainText(event.SubmitLabel)
		}
	}
	limit := 256
	if event.Filter {
		field.Filter = true
		limit = 2048
	}
	if event.Preview != "" {
		if !event.AllowBack || len(event.Preview) > 32<<10 {
			return "", fmt.Errorf("invalid prompt preview")
		}
		lines := strings.Split(event.Preview, "\n")
		for i, line := range lines {
			lines[i] = PlainText(line)
		}
		field.Preview = strings.Join(lines, "\n")
	}
	if len(choices) > limit {
		return "", fmt.Errorf("too many prompt choices")
	}
	for _, choice := range choices {
		if choice == "" || len(choice) > 512 || PlainText(choice) != choice {
			return "", fmt.Errorf("invalid prompt choice")
		}
	}
	var manifest Manifest
	if len(event.DeleteActions) != 0 {
		var err error
		manifest, err = ReadManifest(dir)
		if err != nil {
			return "", err
		}
	}
	options := make([]PromptChoice, 0, len(choices))
	for _, choice := range choices {
		option := PromptChoice{Value: choice, Description: PlainText(event.Descriptions[choice])}
		option.Label = PlainText(event.Labels[choice])
		if key := event.Shortcuts[choice]; len(key) == 1 && key[0] >= '!' && key[0] <= '~' {
			option.Shortcut = rune(key[0])
		}
		if call, ok := event.DeleteActions[choice]; ok {
			var err error
			option.Delete, err = call.bind(ctx, dir, manifest)
			if err != nil {
				return "", err
			}
		}
		options = append(options, option)
	}
	allowBack := event.AllowBack
	value, err := prompt(ctx, field, options, allowBack)
	if err != nil {
		return "", err
	}
	if allowBack && value == "" {
		delete(input.Values, field.ID)
		return "", nil
	}
	maxValue := 4096
	if field.Form != nil {
		maxValue = 64 << 10
	}
	if len(value) > maxValue || (field.Required && value == "") || (len(choices) != 0 && !slices.Contains(choices, value)) {
		return "", fmt.Errorf("invalid prompt value")
	}
	if field.Form != nil {
		var values map[string]string
		if err := json.Unmarshal([]byte(value), &values); err != nil || len(values) != len(*field.Form) {
			return "", fmt.Errorf("invalid prompt form response")
		}
		for _, item := range *field.Form {
			value, exists := values[item.ID]
			if !exists || len(value) > 4096 || len(item.Choices) != 0 && !slices.Contains(item.Choices, value) ||
				item.Checkbox && value != "true" && value != "false" {
				return "", fmt.Errorf("invalid prompt form value")
			}
		}
	}
	input.Values[field.ID] = value
	return value, nil
}

func (table Table) validateGuestRefs(input Input) error {
	if len(table.RowGuests) == 0 {
		return nil
	}
	allowed := make(map[GuestRef]bool, len(input.Guests)+1)
	for _, guest := range input.Guests {
		allowed[GuestRef{ID: guest.ID, Type: guest.Type}] = !guest.Template
	}
	if guest := input.Guest; guest != nil {
		allowed[GuestRef{ID: guest.ID, Type: guest.Type}] = !guest.Template
	}
	for _, guest := range table.RowGuests {
		if guest != nil && !allowed[*guest] {
			return fmt.Errorf("plugin table guest is outside the action inventory")
		}
	}
	return nil
}

func (table Table) validate() error {
	if len(table.Columns) == 0 || len(table.Columns) > 32 || table.Rows == nil || len(table.Rows) > 10000 {
		return fmt.Errorf("invalid plugin table dimensions")
	}
	if len(table.ColumnStyles) != 0 && len(table.ColumnStyles) != len(table.Columns) {
		return fmt.Errorf("plugin column styles do not match columns")
	}
	for _, style := range table.ColumnStyles {
		switch style {
		case "", "primary", "secondary", "info", "status", "usage", "uptime", "agent", "memory":
		default:
			return fmt.Errorf("unknown plugin column style %q", style)
		}
	}
	if len(table.TotalColumns) > len(table.Columns) {
		return fmt.Errorf("too many plugin total columns")
	}
	for _, col := range table.TotalColumns {
		if style := table.ColumnStyle(col); style != "usage" && style != "memory" {
			return fmt.Errorf("plugin totals require usage or memory columns")
		}
	}
	keys := make(map[string]bool, len(table.SortKeys))
	hasDefault := false
	for _, sortKey := range table.SortKeys {
		if sortKey.Column < 0 || sortKey.Column >= len(table.Columns) ||
			len(sortKey.Key) != 1 || sortKey.Key[0] < 'a' || sortKey.Key[0] > 'z' ||
			strings.Contains("asrg", sortKey.Key) || keys[sortKey.Key] || sortKey.Default && hasDefault {
			return fmt.Errorf("invalid plugin table sort shortcut")
		}
		keys[sortKey.Key] = true
		hasDefault = hasDefault || sortKey.Default
	}
	if toggle := table.Toggle; toggle != nil && (toggle.Column < 0 || toggle.Column >= len(table.Columns) || toggle.Value == "" || toggle.Label == "") {
		return fmt.Errorf("invalid plugin table filter")
	}
	if len(table.RowGuests) != 0 && len(table.RowGuests) != len(table.Rows) {
		return fmt.Errorf("plugin table guest references do not match rows")
	}
	for _, row := range table.Rows {
		if len(row) != len(table.Columns) {
			return fmt.Errorf("plugin table row length does not match columns")
		}
	}
	return nil
}

// PlainText removes control characters before rendering untrusted terminal text.
func PlainText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
