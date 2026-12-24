package components

import (
	"context"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (a *App) promptExternalValue(ctx context.Context, field extensions.Field, choices []extensions.PromptChoice, allowBack bool, selected string, previous tview.Primitive, cancel func()) (string, error) {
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
			reply <- value
		}
		closePrompt := func() {
			a.closeExternalPage(externalInputPage, previous)
			cancel()
		}
		title := tview.Escape(extensions.PlainText(field.Label))
		var view tview.Primitive
		if len(choices) > 0 {
			list := tview.NewList()
			showDescriptions := false
			for _, choice := range choices {
				if choice.Description != "" {
					showDescriptions = true
					break
				}
			}
			list.ShowSecondaryText(showDescriptions)
			list.SetBorder(true).SetTitle(title + " (Esc to cancel)")
			for index, choice := range choices {
				label := choice.Label
				if label == "" {
					label = choice.Value
				}
				shortcut := rune(0)
				if choice.Value == extensions.CustomCommandChoice {
					shortcut = '!'
				}
				list.AddItem(tview.Escape(extensions.PlainText(label)), tview.Escape(choiceDescription(choice)), shortcut, nil)
				if choice.Value == selected {
					list.SetCurrentItem(index)
				}
			}
			list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
				if index >= 0 && index < len(choices) {
					finish(choices[index].Value)
				}
			})
			list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
				switch event.Key() {
				case tcell.KeyDelete:
					index := list.GetCurrentItem()
					if index < 0 || index >= len(choices) || choices[index].Delete == nil {
						return nil
					}
					choice := choices[index]
					closeConfirm := func() { a.closeExternalPage(externalDeletePromptPage, list) }
					confirm := CreateConfirmDialog("Delete saved command",
						"Remove this command from Command Runner storage?\n\n"+tview.Escape(extensions.PlainText(choice.Label)),
						func() {
							closeConfirm()
							if ctx.Err() != nil {
								return
							}
							if err := choice.Delete(); err != nil {
								a.ShowMessageSafe("Could not delete command: " + tview.Escape(extensions.PlainText(err.Error())))
								return
							}
							choices = slices.Delete(choices, index, index+1)
							list.RemoveItem(index)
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
					closePrompt()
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
		} else {
			form := newStandardForm()
			var value string
			form.SetBorder(true).SetTitle(title)
			form.AddInputField(title, "", 45, nil, func(text string) { value = text })
			form.AddButton("Continue", func() { finish(value) })
			if allowBack {
				back := func() {
					a.closeExternalPage(externalInputPage, previous)
					reply <- ""
				}
				form.AddButton("Back", back)
				form.SetCancelFunc(back)
			}
			form.AddButton("Cancel", closePrompt)
			if !allowBack {
				form.SetCancelFunc(closePrompt)
			}
			view = form
		}
		a.Pages().AddPage(externalInputPage, newCenteredCappedModal(view, 92, 24), true, true)
		a.SetFocus(view)
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case value := <-reply:
		return value, nil
	}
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
	save := result.SaveCommand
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
		if save != nil && event.Key() == tcell.KeyRune && event.Rune() == 'w' {
			if err := save(); err != nil {
				a.ShowMessageSafe("Could not save command: " + tview.Escape(extensions.PlainText(err.Error())))
			} else {
				save = nil
				output.SetTitle(title + " (Saved, Esc to close)")
			}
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
