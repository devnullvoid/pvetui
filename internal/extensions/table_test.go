package extensions

import (
	"context"
	"testing"

	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestTargetInputScopesInventory(t *testing.T) {
	node := &api.Node{
		Name: "pve", SourceProfile: "selected",
		VMs: []*api.VM{{ID: 101, SourceProfile: "selected"}, {ID: 102, SourceProfile: "other"}},
	}
	got := TargetInput("active", node, nil, Action{Scope: "node", NodeGuests: true})
	if got.SourceProfile != "selected" || len(got.Guests) != 1 || got.Guests[0].ID != 101 {
		t.Fatalf("unexpected inventory: %+v", got)
	}
	if got := TargetInput("active", node, nil, Action{Scope: "node"}); len(got.Guests) != 0 {
		t.Fatalf("action did not request inventory: %+v", got)
	}
}

func TestTableRejectsMismatchedRows(t *testing.T) {
	if err := (Table{Columns: []string{"A", "B"}, Rows: [][]string{{"x"}}}).validate(); err == nil {
		t.Fatal("accepted row with too few cells")
	}
	if err := (Table{Columns: []string{"A"}, Rows: [][]string{}}).validate(); err != nil {
		t.Fatalf("rejected empty report: %v", err)
	}
}

func TestTableGuestRefsScopedToInput(t *testing.T) {
	input := Input{Guests: []Guest{{ID: 101, Type: "lxc"}, {ID: 102, Type: "qemu", Template: true}}}
	for _, id := range []int{102, 103} {
		table := Table{RowGuests: []*GuestRef{{ID: id, Type: "qemu"}}}
		if err := table.validateGuestRefs(input); err == nil {
			t.Fatalf("accepted invalid guest %d", id)
		}
	}
	table := Table{RowGuests: []*GuestRef{{ID: 101, Type: "lxc"}, nil}}
	if err := table.validateGuestRefs(input); err != nil {
		t.Fatal(err)
	}
}

func TestTableFormatsUptimeWithoutChangingNumericSortValue(t *testing.T) {
	table := Table{Columns: []string{"Uptime"}, ColumnStyles: []string{"uptime"}, Rows: [][]string{{"90061"}, {"0"}}}
	if got := table.CellText(0, table.Rows[0][0]); got != "1d 1h 1m" {
		t.Fatalf("uptime displayed as %q", got)
	}
	if got := table.CellText(0, table.Rows[1][0]); got != "N/A" {
		t.Fatalf("zero uptime displayed as %q", got)
	}
	if table.Rows[0][0] != "90061" {
		t.Fatal("duration formatting changed the raw sort value")
	}
}

func TestPromptRejectsPrefilledPassword(t *testing.T) {
	action := Action{Fields: []Field{{ID: "form", Label: "Form"}}}
	event := pluginEvent{Field: "form", Form: []FormField{{ID: "password", Label: "Password", Password: true, Value: "preset"}}}
	_, err := promptValue(t.Context(), "", action, &Input{}, event, func(context.Context, Field, []PromptChoice, bool) (string, error) {
		t.Fatal("prefilled password reached the renderer")
		return "", nil
	})
	if err == nil {
		t.Fatal("prefilled password was accepted")
	}
}
