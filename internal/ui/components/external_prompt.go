package components

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/theme"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type externalPromptState struct {
	selected string
	filter   string
}

func (a *App) promptExternalValue(ctx context.Context, field extensions.Field, choices []extensions.PromptChoice, allowBack bool, state *externalPromptState, previous tview.Primitive, cancel func()) (string, error) {
	reply := make(chan string, 1)
	a.QueueUpdateDraw(func() {
		if ctx.Err() != nil {
			return
		}
		finish := func(value string) {
			if field.Required && value == "" {
				return
			}
			a.closeExternalPage(externalInputPage, previous)
			if value != "" {
				state.selected = value
			}
			reply <- value
		}
		closePrompt := func() {
			a.closeExternalPage(externalInputPage, previous)
			cancel()
		}
		back := func() {
			a.closeExternalPage(externalInputPage, previous)
			reply <- ""
		}
		title := tview.Escape(extensions.PlainText(field.Label))
		var view tview.Primitive
		if field.Form != nil {
			form := newStandardForm()
			form.SetBorder(true).SetTitle(title)
			values := make(map[string]string, len(*field.Form))
			textFields := make(map[string]*tview.InputField)
			submitForm := func() {
				data, _ := json.Marshal(values)
				finish(string(data))
			}
			for _, item := range *field.Form {
				values[item.ID] = item.Value
				label := tview.Escape(extensions.PlainText(item.Label))
				store := func(value string) { values[item.ID] = value }
				switch {
				case item.Password:
					form.AddPasswordField(label, "", 34, '*', store)
				case item.Multiline:
					form.AddTextArea(label, item.Value, 42, 4, 4096, store)
				case item.Checkbox:
					form.AddCheckbox(label, item.Value == "true", func(checked bool) { store(strconv.FormatBool(checked)) })
				case len(item.Choices) == 0:
					input := tview.NewInputField().SetLabel(label).SetText(item.Value).SetFieldWidth(34).SetChangedFunc(store)
					form.AddFormItem(input)
					textFields[item.ID] = input
				default:
					options := make([]string, len(item.Choices))
					for i, choice := range item.Choices {
						options[i] = tview.Escape(choice)
					}
					dropdown := tview.NewDropDown().SetLabel(label).SetOptions(options, nil).
						SetCurrentOption(slices.Index(item.Choices, item.Value))
					dropdown.SetSelectedFunc(func(_ string, index int) {
						if index >= 0 && index < len(item.Choices) {
							choice := item.Choices[index]
							store(choice)
							if value, ok := item.FillValues[choice]; ok {
								textFields[item.FillField].SetText(value)
							}
							if choice == item.SubmitChoice && item.SubmitChoice != "" {
								submitForm()
							}
						}
					})
					form.AddFormItem(dropdown)
				}
			}
			submit := field.SubmitLabel
			if submit == "" {
				submit = "Save"
			}
			form.AddButton(tview.Escape(submit), submitForm)
			if allowBack {
				form.AddButton("Back", back)
				form.SetCancelFunc(back)
			} else {
				form.AddButton("Cancel", closePrompt)
				form.SetCancelFunc(closePrompt)
			}
			view = form
		} else if field.Preview != "" && len(choices) == 0 {
			output := externalPromptPreview(field.Preview)
			output.SetBorder(true).SetTitle(title + " (Esc to go back)")
			output.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
				switch event.Key() {
				case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
					back()
					return nil
				}
				return event
			})
			view = output
		} else if len(choices) > 0 {
			list := tview.NewList().
				SetMainTextColor(theme.Colors.Primary).
				SetSecondaryTextColor(theme.Colors.Secondary).
				SetSelectedStyle(tcell.StyleDefault.Background(theme.Colors.Selection).Foreground(theme.Colors.Primary).Bold(true).Reverse(true)).
				SetHighlightFullLine(true)
			list.SetBorderColor(theme.Colors.Border).SetTitleColor(theme.Colors.Title)
			showDescriptions := false
			for _, choice := range choices {
				if choice.Description != "" {
					showDescriptions = true
					break
				}
			}
			list.ShowSecondaryText(showDescriptions)
			list.SetBorder(true).SetTitle(title + " (Esc to cancel)")
			visibleChoices := choices
			marked := -1
			markSelection := func(index int, _, _ string, _ rune) {
				if marked >= 0 && marked < list.GetItemCount() {
					label, description := list.GetItemText(marked)
					list.SetItemText(marked, "  "+strings.TrimPrefix(label, "› "), description)
				}
				marked = index
				if index >= 0 && index < list.GetItemCount() {
					label, description := list.GetItemText(index)
					list.SetItemText(index, "› "+strings.TrimPrefix(label, "  "), description)
				}
			}
			populate := func(filter string) {
				visibleChoices = filterExternalChoices(choices, filter)
				list.SetChangedFunc(nil)
				list.Clear()
				marked = -1
				for index, choice := range visibleChoices {
					label := choice.Label
					if label == "" {
						label = choice.Value
					}
					list.AddItem("  "+tview.Escape(extensions.PlainText(label)), tview.Escape(choiceDescription(choice)), choice.Shortcut, nil)
					if choice.Value == state.selected {
						list.SetCurrentItem(index)
					}
				}
				markSelection(list.GetCurrentItem(), "", "", 0)
				list.SetChangedFunc(markSelection)
			}
			populate(state.filter)
			list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
				if index >= 0 && index < len(visibleChoices) {
					finish(visibleChoices[index].Value)
				}
			})
			list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
				switch event.Key() {
				case tcell.KeyDelete:
					index := list.GetCurrentItem()
					if index < 0 || index >= len(visibleChoices) || visibleChoices[index].Delete == nil {
						return nil
					}
					choice := visibleChoices[index]
					pending := false
					closeConfirm := func() {
						if !pending {
							a.closeExternalPage(externalDeletePromptPage, list)
						}
					}
					label := choice.Label
					if label == "" {
						label = choice.Value
					}
					confirm := CreateConfirmDialog("Delete saved item",
						"Remove this saved item?\n\n"+tview.Escape(extensions.PlainText(label)),
						func() {
							if pending || ctx.Err() != nil {
								return
							}
							pending = true
							go func() {
								err := choice.Delete()
								a.QueueUpdateDraw(func() {
									if ctx.Err() != nil {
										return
									}
									pending = false
									closeConfirm()
									if err != nil {
										a.ShowMessageSafe("Could not remove item: " + tview.Escape(extensions.PlainText(err.Error())))
										return
									}
									choices = slices.DeleteFunc(choices, func(item extensions.PromptChoice) bool { return item.Value == choice.Value })
									if len(choices) == 0 {
										closePrompt()
										return
									}
									populate(state.filter)
								})
							}()
						}, closeConfirm)
					confirm.SetFocus(1)
					previousCapture := confirm.GetInputCapture()
					confirm.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
						if event.Key() == tcell.KeyEscape {
							closeConfirm()
							return nil
						}
						return previousCapture(event)
					})
					a.Pages().AddPage(externalDeletePromptPage, confirm, true, true)
					a.SetFocus(confirm)
					return nil
				case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
					if allowBack {
						back()
					} else {
						closePrompt()
					}
					return nil
				case tcell.KeyRune:
					switch event.Rune() {
					case 'q':
						closePrompt()
						return nil
					case 'j':
						return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
					case 'k':
						return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
					}
				}
				return event
			})
			view = list
			if allowBack {
				list.SetTitle(title + " (Esc to go back)")
			}
			if field.Filter {
				filter := tview.NewInputField().
					SetLabel("Filter  ").
					SetLabelColor(theme.Colors.HeaderText).
					SetFieldTextColor(theme.Colors.Primary).
					SetFieldBackgroundColor(theme.Colors.Contrast).
					SetText(state.filter)
				filter.SetChangedFunc(func(text string) {
					state.filter = text
					populate(text)
				})
				filter.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
					switch event.Key() {
					case tcell.KeyEscape:
						if allowBack {
							back()
						} else {
							closePrompt()
						}
						return nil
					case tcell.KeyDown, tcell.KeyEnter, tcell.KeyTab:
						a.SetFocus(list)
						return nil
					}
					return event
				})
				capture := list.GetInputCapture()
				list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
					if event.Key() == tcell.KeyRune && event.Rune() == '/' || event.Key() == tcell.KeyTab {
						a.SetFocus(filter)
						return nil
					}
					return capture(event)
				})
				list.SetBorder(false)
				exit := "Cancel"
				if allowBack {
					exit = "Back"
				}
				hint := externalPromptHint("Tab", "Filter / list", "↑↓", "Navigate", "Enter", "Select", "Esc", exit)
				panel := tview.NewFlex().SetDirection(tview.FlexRow).
					AddItem(filter, 1, 0, true).
					AddItem(list, 0, 1, false).
					AddItem(hint, 1, 0, false)
				panel.SetBorder(true).SetBorderColor(theme.Colors.Border).SetTitleColor(theme.Colors.Title).
					SetTitle(" "+title+" ").SetBorderPadding(0, 0, 1, 1)
				view = panel
			}
			if field.Preview != "" {
				output := externalPromptPreview(field.Preview)
				output.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
					switch event.Key() {
					case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
						back()
						return nil
					case tcell.KeyTab:
						a.SetFocus(list)
						return nil
					}
					return event
				})
				capture := list.GetInputCapture()
				list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
					if event.Key() == tcell.KeyTab {
						a.SetFocus(output)
						return nil
					}
					return capture(event)
				})
				list.SetBorder(false)
				panel := tview.NewFlex().SetDirection(tview.FlexRow).
					AddItem(output, 0, 1, false).
					AddItem(list, len(choices), 0, true).
					AddItem(externalPromptHint("↑↓", "Scroll / navigate", "Tab", "Details / actions", "Enter", "Select action", "Esc", "Back"), 1, 0, false)
				panel.SetBorder(true).SetBorderColor(theme.Colors.Border).SetTitleColor(theme.Colors.Title).
					SetTitle(" "+title+" ").SetBorderPadding(0, 0, 1, 1)
				view = panel
			}
		} else {
			form := newStandardForm()
			value := state.selected
			form.SetBorder(true).SetTitle(title)
			form.AddInputField(title, value, 45, nil, func(text string) { value = text })
			form.AddButton("Continue", func() { finish(value) })
			if allowBack {
				form.AddButton("Back", back)
				form.SetCancelFunc(back)
			}
			form.AddButton("Cancel", closePrompt)
			if !allowBack {
				form.SetCancelFunc(closePrompt)
			}
			view = form
		}
		height := 24
		if field.Form != nil {
			height = max(height, 2*len(*field.Form)+7)
			for _, item := range *field.Form {
				if item.Multiline {
					height += 3
				}
			}
		}
		a.Pages().AddPage(externalInputPage, newCenteredCappedModal(view, 92, height), true, true)
		a.SetFocus(view)
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case value := <-reply:
		return value, nil
	}
}

func externalPromptHint(keysAndLabels ...string) *tview.TextView {
	var text strings.Builder
	keyColor := theme.ColorToTag(theme.Colors.HeaderText)
	for i := 0; i < len(keysAndLabels); i += 2 {
		fmt.Fprintf(&text, "[%s]%s[-] %s    ", keyColor, keysAndLabels[i], keysAndLabels[i+1])
	}
	return tview.NewTextView().SetDynamicColors(true).SetTextColor(theme.Colors.Secondary).SetText(text.String())
}

func externalPromptPreview(text string) *tview.TextView {
	lines := strings.Split(text, "\n")
	labelColor := theme.ColorToTag(theme.Colors.HeaderText)
	for i, line := range lines {
		label, value, found := strings.Cut(line, ": ")
		lines[i] = tview.Escape(line)
		if found && len(label) <= 32 {
			lines[i] = fmt.Sprintf("[%s]%s:[-] %s", labelColor, tview.Escape(label), tview.Escape(value))
		}
	}
	output := tview.NewTextView().SetScrollable(true).SetWrap(true).SetWordWrap(true).
		SetDynamicColors(true).SetTextColor(theme.Colors.Primary).SetText(strings.Join(lines, "\n"))
	output.SetBorderColor(theme.Colors.Border).SetTitleColor(theme.Colors.Title)
	return output
}

func filterExternalChoices(choices []extensions.PromptChoice, filter string) []extensions.PromptChoice {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return choices
	}
	var matches []extensions.PromptChoice
	for _, choice := range choices {
		if strings.Contains(strings.ToLower(choice.Value+" "+choice.Label+" "+choice.Description), filter) {
			matches = append(matches, choice)
		}
	}
	return matches
}

func choiceDescription(choice extensions.PromptChoice) string {
	if choice.Delete != nil {
		return choice.Description + " (Delete to remove)"
	}
	return choice.Description
}

func (a *App) showExternalOutput(result extensions.Table, back func()) {
	previous := a.GetFocus()
	output := tview.NewTextView().SetScrollable(true).SetWrap(true).SetWordWrap(true)
	title := tview.Escape(extensions.PlainText(result.Title))
	output.SetBorder(true).SetTitle(title + " (Esc to close)")
	save := result.SaveResult
	saving := false
	if save != nil {
		output.SetTitle(title + " (w to save, Esc to close)")
	}
	var text strings.Builder
	for _, row := range result.Rows {
		if len(row) == 2 && row[0] == "Output" {
			text.WriteString(extensions.PlainText(row[1]))
		} else {
			text.WriteString(extensions.PlainText(strings.Join(row, ": ")))
		}
		text.WriteByte('\n')
	}
	output.SetText(text.String())
	output.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if saving {
			return nil
		}
		if save != nil && event.Key() == tcell.KeyRune && event.Rune() == 'w' {
			saving = true
			output.SetTitle(title + " (Saving...)")
			go func() {
				err := save()
				a.QueueUpdateDraw(func() {
					saving = false
					if err != nil {
						output.SetTitle(title + " (w to save, Esc to close)")
						a.ShowMessageSafe("Could not save result: " + tview.Escape(extensions.PlainText(err.Error())))
						return
					}
					save = nil
					output.SetTitle(title + " (Saved, Esc to close)")
				})
			}()
			return nil
		}
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
			a.closeExternalPage(externalTablePage, previous)
			if back != nil {
				back()
			}
			return nil
		}
		return event
	})
	a.Pages().AddPage(externalTablePage, newCenteredCappedModal(output, 110, 32), true, true)
	a.SetFocus(output)
}
