package extensions

import (
	"context"
	"fmt"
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
	Values        map[string]string `json:"values,omitempty"`
	SourceProfile string            `json:"source_profile,omitempty"`
	Node          string            `json:"node,omitempty"`
	Guest         *Guest            `json:"guest,omitempty"`
	Guests        []Guest           `json:"guests,omitempty"`
}

// Guest is the read-only inventory projection exposed to plugins.
type Guest struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Status      string  `json:"status"`
	Template    bool    `json:"template,omitempty"`
	CPU         float64 `json:"cpu,omitempty"`
	Mem         int64   `json:"mem,omitempty"`
	MaxMem      int64   `json:"max_mem,omitempty"`
	Uptime      int64   `json:"uptime,omitempty"`
	IP          string  `json:"ip,omitempty"`
	Tags        string  `json:"tags,omitempty"`
	AgentStatus string  `json:"agent_status,omitempty"`
}

// Table is a plugin-defined title, column headers and rows of plain text.
type Table struct {
	Title        string       `json:"title,omitempty"`
	Columns      []string     `json:"columns"`
	Rows         [][]string   `json:"rows"`
	RowGuests    []*GuestRef  `json:"row_guests,omitempty"`
	ColumnStyles []string     `json:"column_styles,omitempty"`
	Toggle       *TableToggle `json:"toggle,omitempty"`
	SortKeys     []TableSort  `json:"sort_keys,omitempty"`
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
	if len(table.ColumnStyles) > column && table.ColumnStyles[column] == "uptime" {
		seconds, _ := strconv.ParseInt(value, 10, 64)
		return display.FormatUptime(seconds)
	}
	return PlainText(value)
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
	return Guest{ID: vm.ID, Name: vm.Name, Type: vm.Type, Status: vm.Status, Template: vm.Template, CPU: vm.CPU, Mem: vm.Mem, MaxMem: vm.MaxMem, Uptime: vm.Uptime, IP: vm.IP, Tags: vm.Tags}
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

// RunTable runs a plugin action and checks the table before either UI renders it.
func RunTable(ctx context.Context, dir string, action Action, input Input, progress func(string)) (Table, error) {
	if err := action.ValidateValues(input.Values); err != nil {
		return Table{}, err
	}
	wire := input
	if !action.NodeGuests {
		wire.Guests = nil
	}
	host := func(operation string) (any, error) {
		if operation != "node.guests" || action.Scope != "node" || !slices.Contains(action.HostOperations, operation) {
			return nil, fmt.Errorf("host operation not granted")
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
	return table, nil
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
		case "", "primary", "secondary", "info", "status", "usage", "uptime", "agent":
		default:
			return fmt.Errorf("unknown plugin column style %q", style)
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
