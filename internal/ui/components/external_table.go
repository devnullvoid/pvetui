package components

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/display"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/theme"
	"github.com/devnullvoid/pvetui/pkg/api"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type externalTableRefresh func(context.Context, extensions.Input) (extensions.Table, extensions.Input, error)

func (a *App) showExternalTable(ctx context.Context, result extensions.Table, input extensions.Input, refresh externalTableRefresh, back func()) {
	ctx, cancel := context.WithCancel(ctx)
	previous := a.GetFocus()
	table := tview.NewTable().SetFixed(1, 0).SetSelectable(true, false)
	filter := tview.NewInputField().SetLabel("Filter: ")
	help := tview.NewTextView()
	status := tview.NewTextView()
	summary := tview.NewTextView()
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(filter, 1, 0, false).
		AddItem(table, 0, 1, true).
		AddItem(summary, 1, 0, false).
		AddItem(help, 1, 0, false).
		AddItem(status, 1, 0, false)
	layout.SetBorder(true).SetTitle(tview.Escape(extensions.PlainText(result.Title)))

	column := -1
	descending := false
	for _, key := range result.SortKeys {
		if key.Default {
			column, descending = key.Column, key.Descending
		}
	}
	toggleOn := result.Toggle != nil && result.Toggle.DefaultOn
	var rows []int
	refreshing := false
	closeTable := func() {
		cancel()
		a.closeExternalPage(externalTablePage, previous)
		if back != nil {
			back()
		}
	}
	draw := func() {
		var toggle *extensions.TableToggle
		controls := "/ Filter  s/S Sort  Esc Back"
		if refresh != nil {
			controls += "  r Refresh"
		}
		if len(result.SortKeys) > 0 {
			keys := make([]string, 0, len(result.SortKeys))
			for _, key := range result.SortKeys {
				keys = append(keys, key.Key)
			}
			controls += "  Sort: " + strings.Join(keys, "/")
		}
		if len(result.RowGuests) > 0 {
			controls += "  Enter Open guest"
		}
		if result.Toggle != nil {
			controls += "  a " + extensions.PlainText(result.Toggle.Label)
			if toggleOn {
				toggle = result.Toggle
				controls += " [on]"
			}
		}
		rows = externalTableOrder(result.Rows, filter.GetText(), column, descending, toggle, result.ColumnStyle(column))
		summary.SetText(externalTableSummary(result, rows))
		help.SetText(controls)
		table.Clear()
		for i, header := range result.Columns {
			label := extensions.PlainText(header)
			if i == column {
				if descending {
					label += " ↓"
				} else {
					label += " ↑"
				}
			}
			table.SetCell(0, i, tview.NewTableCell(tview.Escape(label)).SetTextColor(theme.Colors.HeaderText).SetSelectable(false))
		}
		for display, row := range rows {
			for col, value := range result.Rows[row] {
				cell := tview.NewTableCell(tview.Escape(result.CellText(col, value)))
				if len(result.ColumnStyles) != 0 {
					styleExternalCell(cell, result.ColumnStyles[col], value)
				}
				table.SetCell(display+1, col, cell)
			}
		}
		if len(rows) == 0 {
			table.SetCell(1, 0, tview.NewTableCell("No matching rows").SetTextColor(theme.Colors.Warning).SetSelectable(false))
		}
		table.Select(1, 0)
	}
	filter.SetChangedFunc(func(string) { draw() })
	filter.SetDoneFunc(func(tcell.Key) { a.SetFocus(table) })
	table.SetSelectedFunc(func(row, _ int) {
		if row <= 0 || row > len(rows) || len(result.RowGuests) == 0 {
			return
		}
		guest := result.RowGuests[rows[row-1]]
		if guest == nil {
			return
		}
		if a.jumpToExternalGuest(input, *guest) {
			cancel()
			a.closeExternalPage(externalTablePage, a.vmList)
		}
	})
	table.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
			closeTable()
			return nil
		case tcell.KeyRune:
			shortcut := strings.ToLower(string(event.Rune()))
			for _, key := range result.SortKeys {
				if shortcut != key.Key {
					continue
				}
				if column == key.Column {
					descending = !descending
				} else {
					column, descending = key.Column, key.Descending
				}
				draw()
				return nil
			}
			switch event.Rune() {
			case 'q', 'Q':
				closeTable()
				return nil
			case 'g', 'G':
				return tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone)
			case '/':
				a.SetFocus(filter)
				return nil
			case 'r', 'R':
				if refresh == nil || refreshing {
					return nil
				}
				refreshing = true
				status.SetText("Refreshing metrics…")
				prior := input
				go func() {
					next, nextInput, err := refresh(ctx, prior)
					if ctx.Err() != nil {
						return
					}
					a.QueueUpdateDraw(func() {
						if ctx.Err() != nil {
							return
						}
						refreshing = false
						if err != nil {
							status.SetText("Refresh failed: " + extensions.PlainText(err.Error()))
							return
						}
						result, input = next, nextInput
						if column >= len(result.Columns) {
							column = -1
						}
						layout.SetTitle(tview.Escape(extensions.PlainText(result.Title)))
						status.SetText("Metrics refreshed")
						draw()
					})
				}()
				return nil
			case 'a', 'A':
				if result.Toggle != nil {
					toggleOn = !toggleOn
					draw()
					return nil
				}
			case 's':
				column = (column + 1) % len(result.Columns)
				descending = false
				draw()
				return nil
			case 'S':
				if column < 0 {
					column = 0
				}
				descending = !descending
				draw()
				return nil
			}
		}
		return event
	})
	draw()
	a.Pages().AddPage(externalTablePage, newCenteredCappedModal(layout, 110, 32), true, true)
	a.SetFocus(table)
}

func styleExternalCell(cell *tview.TableCell, style, value string) {
	switch style {
	case "primary":
		cell.SetTextColor(theme.Colors.Primary)
	case "secondary", "uptime":
		cell.SetTextColor(theme.Colors.Secondary)
	case "info":
		cell.SetTextColor(theme.Colors.Info)
	case "status":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case api.VMStatusRunning:
			cell.SetTextColor(theme.Colors.Success)
		case api.VMStatusStopped:
			cell.SetTextColor(theme.Colors.Error)
		default:
			cell.SetTextColor(theme.Colors.Warning)
		}
	case "agent":
		switch strings.ToLower(value) {
		case "running":
			cell.SetTextColor(theme.Colors.Success)
		case "enabled":
			cell.SetTextColor(theme.Colors.Warning)
		default:
			cell.SetTextColor(theme.Colors.Secondary)
		}
	case "memory":
		cell.SetTextColor(theme.GetUsageColor(extensions.MemoryPercent(value)))
	case "usage":
		if usage, err := strconv.ParseFloat(value, 64); err == nil {
			cell.SetTextColor(theme.GetUsageColor(usage)).SetAlign(tview.AlignRight)
		}
	}
}

func externalTableOrder(values [][]string, query string, column int, descending bool, toggle *extensions.TableToggle, style string) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	rows := make([]int, 0, len(values))
	for index, cells := range values {
		if toggle != nil && !strings.EqualFold(strings.TrimSpace(cells[toggle.Column]), toggle.Value) {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(strings.Join(cells, " ")), query) {
			rows = append(rows, index)
		}
	}
	if column < 0 {
		return rows
	}
	// Treat a column as numeric only when every visible value is numeric.
	numbers := make(map[int]float64, len(rows))
	for _, row := range rows {
		if style == "memory" {
			numbers[row] = extensions.MemoryPercent(values[row][column])
			continue
		}
		value, err := strconv.ParseFloat(values[row][column], 64)
		if err != nil || math.IsNaN(value) {
			numbers = nil
			break
		}
		numbers[row] = value
	}
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i], rows[j]
		if descending {
			left, right = right, left
		}
		if numbers != nil {
			return numbers[left] < numbers[right]
		}
		return strings.ToLower(values[left][column]) < strings.ToLower(values[right][column])
	})
	return rows
}

func externalTableSummary(table extensions.Table, rows []int) string {
	summary := fmt.Sprintf("Showing %d/%d rows", len(rows), len(table.Rows))
	if toggle := table.Toggle; toggle != nil {
		matching := 0
		for _, row := range table.Rows {
			if strings.EqualFold(strings.TrimSpace(row[toggle.Column]), toggle.Value) {
				matching++
			}
		}
		summary += fmt.Sprintf("  •  %d %s", matching, extensions.PlainText(toggle.Value))
	}
	for _, col := range table.TotalColumns {
		label := extensions.PlainText(table.Columns[col])
		switch table.ColumnStyle(col) {
		case "usage":
			var total float64
			for _, row := range rows {
				value, _ := strconv.ParseFloat(table.Rows[row][col], 64)
				total += value
			}
			summary += fmt.Sprintf("  •  Σ%s %.1f%%", strings.TrimSuffix(label, " %"), total)
		case "memory":
			var used, total int64
			for _, row := range rows {
				u, t := extensions.MemoryBytes(table.Rows[row][col])
				used, total = used+u, total+t
			}
			summary += fmt.Sprintf("  •  Σ%s %s / %s", label, display.FormatBytes(used), display.FormatBytes(total))
		}
	}
	return summary
}

func (a *App) jumpToExternalGuest(input extensions.Input, ref extensions.GuestRef) bool {
	if a.vmList != nil {
		for index, vm := range a.vmList.GetVMs() {
			if vm == nil || vm.Template || vm.ID != ref.ID || vm.Type != ref.Type || vm.Node != input.Node {
				continue
			}
			profile := vm.SourceProfile
			if profile == "" && !a.IsGroupMode() {
				profile = a.Config().ActiveProfile
			}
			if profile == input.SourceProfile {
				a.vmList.SetCurrentItem(index)
				a.Pages().SwitchToPage(api.PageGuests)
				return true
			}
		}
	}
	a.ShowMessageSafe("Guest is not visible in the current guest list.")
	return false
}
