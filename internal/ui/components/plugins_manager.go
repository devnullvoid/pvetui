package components

import (
	"slices"
	"sort"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/theme"
)

func (m *pluginPackageMenu) showEnablement(infos []extensions.Manifest) {
	a := m.app
	type pluginEntry struct {
		info    extensions.Manifest
		enabled bool
	}

	entries := make([]pluginEntry, len(infos))
	enabledSet := make(map[string]struct{}, len(a.config.Plugins.Enabled))
	for _, id := range a.config.Plugins.Enabled {
		if id == "" {
			continue
		}
		enabledSet[id] = struct{}{}
	}

	for i, info := range infos {
		_, enabled := enabledSet[info.ID]
		entries[i] = pluginEntry{
			info:    info,
			enabled: enabled,
		}
	}

	originalEnabled := append([]string(nil), a.config.Plugins.Enabled...)
	var unavailable []string
	for _, id := range originalEnabled {
		if !slices.ContainsFunc(infos, func(info extensions.Manifest) bool { return info.ID == id }) {
			unavailable = append(unavailable, id)
		}
	}

	list := tview.NewList().
		ShowSecondaryText(true)
	list.SetBorder(false)
	list.SetHighlightFullLine(true)
	list.SetSelectedStyle(tcell.StyleDefault.Background(theme.Colors.Selection).Foreground(theme.Colors.Primary).Attributes(tcell.AttrReverse))

	updateList := func() {
		current := list.GetCurrentItem()
		list.Clear()
		checkedMarker := tview.Escape("[x]")
		uncheckedMarker := tview.Escape("[ ]")
		for _, entry := range entries {
			marker := uncheckedMarker
			if entry.enabled {
				marker = checkedMarker
			}
			list.AddItem(marker+" "+pluginMenuText(entry.info.Name), entry.info.ID, 0, nil)
		}
		if current >= 0 && current < len(entries) {
			list.SetCurrentItem(current)
		}
	}

	toggleAt := func(index int) {
		if index < 0 || index >= len(entries) {
			return
		}
		entries[index].enabled = !entries[index].enabled
		updateList()
	}

	updateList()

	closeDialog := m.home

	var saveButton, cancelButton *tview.Button

	saveChanges := func() {
		enabledIDs := append([]string(nil), unavailable...)
		for _, entry := range entries {
			if entry.enabled {
				enabledIDs = append(enabledIDs, entry.info.ID)
			}
		}

		sort.Strings(enabledIDs)
		before := slices.Clone(originalEnabled)
		sort.Strings(before)
		if slices.Equal(before, enabledIDs) {
			closeDialog()
			return
		}

		a.config.Plugins.Enabled = enabledIDs

		if err := a.SaveConfigPreservingSOPS(); err != nil {
			a.config.Plugins.Enabled = originalEnabled
			a.showMessageSafe("Failed to save plugin configuration: " + pluginMenuText(err.Error()))
			return
		}

		m.notice("Plugin enablement saved. Restart pvetui to apply changes.", closeDialog)
	}

	list.SetSelectedFunc(func(index int, _ string, _ string, _ rune) {
		toggleAt(index)
	})

	navigationCapture := createNavigationInputCapture(a, nil, nil)
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if navigationCapture != nil {
			event = navigationCapture(event)
			if event == nil {
				return nil
			}
		}

		switch event.Key() {
		case tcell.KeyRune:
			switch event.Rune() {
			case ' ':
				toggleAt(list.GetCurrentItem())
				return nil
			case 's', 'S':
				saveChanges()
				return nil
			case 'c', 'C':
				closeDialog()
				return nil
			}
		case tcell.KeyTab:
			a.SetFocus(saveButton)
			return nil
		case tcell.KeyBacktab:
			a.SetFocus(cancelButton)
			return nil
		case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
			closeDialog()
			return nil
		}

		return event
	})

	helpText := tview.NewTextView()
	helpText.SetText("space: toggle  s:save  c:cancel")
	helpText.SetTextAlign(tview.AlignCenter)
	helpText.SetDynamicColors(true)
	helpText.SetTextColor(theme.Colors.Secondary)

	saveButton = tview.NewButton("Save").
		SetSelectedFunc(saveChanges)
	cancelButton = tview.NewButton("Cancel").
		SetSelectedFunc(closeDialog)

	saveButton.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
			closeDialog()
			return nil
		case tcell.KeyTab:
			a.SetFocus(cancelButton)
			return nil
		case tcell.KeyBacktab:
			a.SetFocus(list)
			return nil
		}

		return event
	})

	cancelButton.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
			closeDialog()
			return nil
		case tcell.KeyTab:
			a.SetFocus(list)
			return nil
		case tcell.KeyBacktab:
			a.SetFocus(saveButton)
			return nil
		}

		return event
	})

	buttonBar := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(nil, 0, 1, false).
		AddItem(saveButton, 0, 1, false).
		AddItem(tview.NewBox(), 2, 0, false).
		AddItem(cancelButton, 0, 1, false).
		AddItem(nil, 0, 1, false)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(list, 0, 1, true).
		AddItem(helpText, 1, 0, false).
		AddItem(buttonBar, 1, 0, false)

	frame := tview.NewFrame(layout)
	frame.SetBorder(true)
	frame.SetTitle(" Enable or Disable Plugins ")
	frame.SetBorderColor(theme.Colors.Border)
	frame.SetTitleColor(theme.Colors.Primary)

	a.pages.AddPage(pluginPackagesPage, newCenteredCappedModal(frame, 76, min(28, len(entries)*2+7)), true, true)
	a.SetFocus(list)
}
