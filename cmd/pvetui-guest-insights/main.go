// The Guest Insights executable contributes a node inventory report to pvetui.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func main() {
	if err := report(os.Stdin, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func report(in io.Reader, out io.Writer) error {
	decoder := json.NewDecoder(in)
	encoder := json.NewEncoder(out)
	var request extensions.Request
	if err := decoder.Decode(&request); err != nil {
		return fmt.Errorf("decode guest report request: %w", err)
	}
	if request.ProtocolVersion != 1 || request.Action != "list" {
		return fmt.Errorf("unsupported Guest Insights request")
	}
	var input extensions.Input
	if err := json.Unmarshal(request.Input, &input); err != nil {
		return fmt.Errorf("decode report input: %w", err)
	}
	if err := encoder.Encode(map[string]string{"type": "progress", "message": "Reading node inventory"}); err != nil {
		return fmt.Errorf("send progress: %w", err)
	}
	if err := encoder.Encode(map[string]string{"type": "host_request", "id": "inventory", "operation": "node.guests"}); err != nil {
		return fmt.Errorf("request node inventory: %w", err)
	}
	var reply struct {
		Type   string             `json:"type"`
		ID     string             `json:"id"`
		Result []extensions.Guest `json:"result"`
	}
	if err := decoder.Decode(&reply); err != nil {
		return fmt.Errorf("decode node inventory: %w", err)
	}
	if reply.Type != "host_response" || reply.ID != "inventory" || reply.Result == nil {
		return fmt.Errorf("node inventory unavailable")
	}

	result := extensions.Table{
		Title:        "Guest Insights • " + input.Node,
		Columns:      []string{"ID", "Guest", "Type", "Status", "CPU %", "Memory %", "Uptime", "IP", "Tags", "Agent"},
		Rows:         make([][]string, 0, len(reply.Result)),
		ColumnStyles: []string{"primary", "primary", "secondary", "status", "usage", "usage", "uptime", "primary", "info", "agent"},
		SortKeys: []extensions.TableSort{
			{Column: 1, Key: "n"}, {Column: 4, Key: "c", Descending: true, Default: true},
			{Column: 5, Key: "m", Descending: true}, {Column: 6, Key: "u", Descending: true},
			{Column: 0, Key: "i"},
		},
		Toggle: &extensions.TableToggle{Column: 3, Value: "running", Label: "Running only", DefaultOn: true},
	}
	query := strings.ToLower(strings.TrimSpace(input.Values["search"]))
	for _, guest := range reply.Result {
		if guest.Template {
			continue
		}
		memory := float64(0)
		if guest.MaxMem > 0 {
			memory = 100 * float64(guest.Mem) / float64(guest.MaxMem)
		}
		row := []string{strconv.Itoa(guest.ID), guest.Name, guest.Type, guest.Status,
			fmt.Sprintf("%.1f", guest.CPU*100), fmt.Sprintf("%.1f", memory), strconv.FormatInt(guest.Uptime, 10), guest.IP, guest.Tags, agentLabel(guest)}
		if query != "" && !strings.Contains(strings.ToLower(strings.Join(row, " ")), query) {
			continue
		}
		result.Rows = append(result.Rows, row)
		result.RowGuests = append(result.RowGuests, &extensions.GuestRef{ID: guest.ID, Type: guest.Type})
	}
	if err := encoder.Encode(struct {
		Type   string           `json:"type"`
		Result extensions.Table `json:"result"`
	}{Type: "result", Result: result}); err != nil {
		return fmt.Errorf("write guest report: %w", err)
	}
	return nil
}

func agentLabel(guest extensions.Guest) string {
	if guest.Type != "qemu" {
		return "N/A"
	}
	switch guest.AgentStatus {
	case "running":
		return "Running"
	case "enabled":
		return "Enabled"
	case "disabled":
		return "Disabled"
	default:
		return "Unknown"
	}
}
