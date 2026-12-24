package components

import (
	"slices"
	"testing"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func TestExternalTableOrderKeepsOriginalRowIndexes(t *testing.T) {
	rows := [][]string{{"10", "Web"}, {"2", "Web proxy"}, {"1", "DB"}}
	for _, test := range []struct {
		desc bool
		want []int
	}{
		{false, []int{1, 0}},
		{true, []int{0, 1}},
	} {
		if got := externalTableOrder(rows, "WEB", 0, test.desc, nil, ""); !slices.Equal(got, test.want) {
			t.Fatalf("got row indexes %v, want %v", got, test.want)
		}
	}
}

func TestExternalTableTogglePreservesGuestRowIndex(t *testing.T) {
	rows := [][]string{{"10", "stopped"}, {"2", "running"}, {"1", "running"}}
	toggle := &extensions.TableToggle{Column: 1, Value: "running"}
	if got := externalTableOrder(rows, "runn", 0, false, toggle, ""); !slices.Equal(got, []int{2, 1}) {
		t.Fatalf("unexpected filtered rows: %v", got)
	}
}

func TestExternalTableSummaryTotalsVisibleRows(t *testing.T) {
	table := extensions.Table{
		Columns:      []string{"CPU %", "Memory"},
		ColumnStyles: []string{"usage", "memory"},
		TotalColumns: []int{0, 1},
		Rows:         [][]string{{"5", "1073741824/2147483648"}, {"70", "2147483648/4294967296"}},
	}
	want := "Showing 1/2 rows  •  ΣCPU 5.0%  •  ΣMemory 1.00 GB / 2.00 GB"
	if got := externalTableSummary(table, []int{0}); got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
}
