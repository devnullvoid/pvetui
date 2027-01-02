package components

import (
	"slices"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func TestExternalTableSortAndBackShortcuts(t *testing.T) {
	for _, key := range []string{"m", "q"} {
		t.Run(key, func(t *testing.T) {
			app := &App{Application: tview.NewApplication(), pages: tview.NewPages()}
			previous := tview.NewBox()
			app.pages.AddPage("main", previous, true, true)
			app.SetFocus(previous)
			backCalls := 0
			app.showExternalTable(t.Context(), extensions.Table{
				Columns:  []string{"ID", "Name"},
				Rows:     [][]string{{"1", "web"}, {"2", "db"}},
				SortKeys: []extensions.TableSort{{Column: 1, Key: key}},
			}, extensions.Input{}, nil, func() { backCalls++ })
			table := app.GetFocus().(*tview.Table)
			table.InputHandler()(tcell.NewEventKey(tcell.KeyRune, rune(key[0]-'a'+'A'), tcell.ModNone), nil)
			if got := table.GetCell(1, 1).Text; got != "db" {
				t.Fatalf("uppercase sort shortcut left %q as the first row", got)
			}
			if key == "q" {
				if !app.pages.HasPage(externalTablePage) {
					t.Fatal("assigned q shortcut closed the table")
				}
				table.InputHandler()(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), nil)
			} else {
				table.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'Q', tcell.ModNone), nil)
			}
			if app.pages.HasPage(externalTablePage) || app.GetFocus() != previous || backCalls != 1 {
				t.Fatalf("back shortcut did not close the table and restore focus (callbacks: %d)", backCalls)
			}
		})
	}
}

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
