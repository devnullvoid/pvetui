package components

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/utils"
	"github.com/devnullvoid/pvetui/pkg/api"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type externalPlugin struct {
	manifest extensions.Manifest
	dir      string
}

type externalGlobalAction struct {
	label    string
	shortcut rune
	run      func()
}

const (
	externalTablePage        = "external-plugin-table"
	externalInputPage        = "external-plugin-input"
	externalDeletePromptPage = "external-plugin-delete"
	externalProgressPage     = "external-plugin-progress"
)

// NewExternalPlugin adapts manifest-declared actions to the host UI.
func NewExternalPlugin(manifest extensions.Manifest, dir string) Plugin {
	return &externalPlugin{manifest: manifest, dir: dir}
}

func (p *externalPlugin) ID() string        { return p.manifest.ID }
func (p *externalPlugin) Name() string      { return extensions.PlainText(p.manifest.Name) }
func (*externalPlugin) Description() string { return "Installed external plugin" }
func (*externalPlugin) ModalPageNames() []string {
	return []string{externalTablePage, externalInputPage, externalProgressPage, externalDeletePromptPage}
}
func (*externalPlugin) Shutdown(context.Context) error { return nil }

func (p *externalPlugin) Initialize(ctx context.Context, app *App, registrar PluginRegistrar) error {
	for _, action := range p.manifest.Actions {
		if action.StructuredResult {
			continue
		}
		id := p.manifest.ID + "." + action.ID
		label := extensions.PlainText(action.Label)
		switch action.Scope {
		case "global":
			app.pluginRegistry.externalGlobalActions = append(app.pluginRegistry.externalGlobalActions, externalGlobalAction{
				label: label, shortcut: action.MenuShortcut(),
				run: func() { p.run(ctx, app, action, nil, nil) },
			})
		case "node":
			registrar.RegisterNodeAction(NodeAction{ID: id, Label: label, Shortcut: action.MenuShortcut(),
				IsAvailable: func(node *api.Node) bool {
					return !action.NeedsTargetExecution() || node != nil && node.Online
				},
				Handler: func(ctx context.Context, app *App, node *api.Node) error {
					p.run(ctx, app, action, node, nil)
					return nil
				},
			})
		case "guest":
			registrar.RegisterGuestAction(GuestAction{ID: id, Label: label, Shortcut: action.MenuShortcut(),
				IsAvailable: func(node *api.Node, vm *api.VM) bool {
					if node == nil || vm == nil || action.GuestType != "" && action.GuestType != vm.Type {
						return false
					}
					return !action.NeedsTargetExecution() || node.Online && !vm.Template &&
						(vm.Type == api.VMTypeLXC || vm.Type == api.VMTypeQemu && vm.AgentEnabled && vm.AgentRunning)
				},
				Handler: func(ctx context.Context, app *App, node *api.Node, vm *api.VM) error {
					p.run(ctx, app, action, node, vm)
					return nil
				},
			})
		}
	}
	return nil
}

func (p *externalPlugin) run(ctx context.Context, app *App, action extensions.Action, node *api.Node, vm *api.VM) {
	input := extensions.TargetInput(app.Config().ActiveProfile, node, vm, action)
	if action.ClusterInventory {
		input.Inventory = extensions.ProjectInventory(app.Config(), app.NodeList().GetNodes(), app.VMList().GetVMs())
		switch page, _ := app.Pages().GetFrontPage(); page {
		case api.PageNodes:
			input.Inventory.Select(app.NodeList().GetSelectedNode(), nil)
		case api.PageGuests:
			input.Inventory.Select(nil, app.VMList().GetSelectedVM())
		}
	}
	if action.Profiles {
		input.Profiles = slices.Sorted(maps.Keys(app.Config().Profiles))
	}
	if action.OpensTargetTerminal() {
		input.SSHUser = app.Config().ResolveSSHSettings(input.SourceProfile).SSHUser
	}
	if err := input.ReadLegacyProfiles(app.Config(), action); err != nil {
		app.ShowMessageSafe(tview.Escape(err.Error()))
		return
	}
	var client *api.Client
	if vm != nil && action.NeedsTargetExecution() {
		client, _ = app.getClientForVM(vm)
	} else if node != nil && (action.NeedsNodeGuests() || action.NeedsTargetExecution()) {
		client, _ = app.getClientForNode(node)
	}
	address := ""
	if node != nil {
		address = node.IP
	}
	if action.PromptsForValues() || !slices.ContainsFunc(action.Fields, func(field extensions.Field) bool { return !field.CLIOnly }) {
		p.execute(ctx, app, action, input, client, address, nil)
		return
	}

	previous := app.GetFocus()
	form := newStandardForm()
	form.SetBorder(true).SetTitle(tview.Escape(extensions.PlainText(action.Label)))
	input.Values = make(map[string]string, len(action.Fields))
	for _, field := range action.Fields {
		if field.CLIOnly {
			continue
		}
		form.AddInputField(tview.Escape(extensions.PlainText(field.Label)), "", 34, nil, func(value string) {
			input.Values[field.ID] = value
		})
	}
	closeForm := func() { app.closeExternalPage(externalInputPage, previous) }
	form.AddButton("Run", func() {
		if err := action.ValidateValues(input.Values); err != nil {
			app.ShowMessageSafe(tview.Escape(err.Error()))
			return
		}
		closeForm()
		p.execute(ctx, app, action, input, client, address, nil)
	})
	form.AddButton("Cancel", closeForm)
	form.SetCancelFunc(closeForm)
	app.Pages().AddPage(externalInputPage, newCenteredCappedModal(form, 75, 24), true, true)
	app.SetFocus(form)
}

func (p *externalPlugin) execute(ctx context.Context, app *App, action extensions.Action, input extensions.Input, client *api.Client, address string, selection map[string]string) {
	runCtx, cancel := context.WithCancel(ctx)
	previous := app.GetFocus()
	progress := tview.NewTextView().SetText("Running plugin. Esc to cancel.")
	progress.SetBorder(true).SetTitle(tview.Escape(extensions.PlainText(action.Label)))
	progress.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
			cancel()
			app.closeExternalPage(externalProgressPage, previous)
			return nil
		}
		return event
	})
	app.Pages().AddPage(externalProgressPage, newCenteredCappedModal(progress, 75, 10), true, true)
	app.SetFocus(progress)

	go func() {
		defer cancel()
		input.ReadGuestAgentStatuses(runCtx, client, action)
		promptStates := make(map[string]*externalPromptState)
		selected := make(map[string]string)
		changed := false
		host := extensions.CommandHost{Client: client, Config: app.Config(), Address: address, ProfileClient: func(profile string) (*api.Client, error) {
			return app.getClientForVM(&api.VM{SourceProfile: profile})
		}}
		if slices.Contains(action.HostOperations, extensions.TargetTerminalOperation) {
			host.Terminal = func(ctx context.Context, command string) error {
				if changed {
					return fmt.Errorf("this session already ran a terminal command")
				}
				err := app.runExternalTerminal(ctx, func() error {
					err := extensions.RunTargetTerminal(ctx, app.Config(), input, address, command, os.Stdout)
					if ctx.Err() == nil {
						utils.WaitForEnterToReturn(err, "Command finished. Review the terminal output for the result.", "Command failed.")
					}
					return err
				})
				changed = err == nil
				return err
			}
		}
		if action.OpensLocalTerminal() {
			host.LocalTerminal = func(ctx context.Context, request extensions.LocalTerminalRequest) (extensions.LocalTerminalResult, error) {
				var result extensions.LocalTerminalResult
				err := app.runExternalTerminal(ctx, func() error {
					var err error
					result, err = extensions.RunLocalTerminal(ctx, request, os.Stdin, os.Stdout)
					if ctx.Err() == nil {
						status := err
						if status == nil && result.ExitCode != 0 {
							status = fmt.Errorf("terminal exit code %d", result.ExitCode)
						}
						utils.WaitForEnterToReturn(status, "Command finished. Review the terminal output for the result.", "Command failed")
					}
					return err
				})
				return result, err
			}
		}
		var recent []string
		result, err := extensions.RunTable(runCtx, p.dir, action, input, func(message string) {
			if runCtx.Err() == nil {
				recent = append(recent, extensions.PlainText(message))
				if len(recent) > 7 {
					recent = recent[1:]
				}
				text := strings.Join(recent, "\n")
				app.QueueUpdateDraw(func() { progress.SetText(text + "\nEsc to cancel.") })
			}
		}, host, func(promptCtx context.Context, field extensions.Field, choices []extensions.PromptChoice, allowBack bool) (string, error) {
			state := promptStates[field.ID]
			if state == nil {
				state = &externalPromptState{selected: field.Selected}
				if prior := selection[field.ID]; slices.ContainsFunc(choices, func(choice extensions.PromptChoice) bool { return choice.Value == prior }) {
					state.selected = prior
				}
				promptStates[field.ID] = state
			}
			value, err := app.promptExternalValue(promptCtx, field, choices, allowBack, state, progress, func() {
				cancel()
				app.closeExternalPage(externalProgressPage, previous)
			})
			if err == nil && value != "" && len(choices) != 0 {
				selected[field.ID] = value
			}
			return value, err
		})
		if changed {
			app.ClearAPICache()
			go app.ManualRefresh()
		}
		if runCtx.Err() != nil {
			return
		}
		app.QueueUpdateDraw(func() {
			if runCtx.Err() != nil {
				return
			}
			app.Pages().RemovePage(externalDeletePromptPage)
			app.Pages().RemovePage(externalInputPage)
			app.closeExternalPage(externalProgressPage, previous)
			if err != nil {
				app.ShowMessageSafe(tview.Escape(p.Name() + ": " + extensions.PlainText(err.Error())))
				return
			}
			if result.Title == "" {
				result.Title = action.Label
			}
			var refresh externalTableRefresh
			if client != nil && action.NeedsNodeGuests() {
				refresh = func(ctx context.Context, prior extensions.Input) (extensions.Table, extensions.Input, error) {
					ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
					defer cancel()
					node := &api.Node{Name: prior.Node}
					guests, err := client.ListNodeGuestsContext(ctx, node.Name)
					if err != nil {
						return extensions.Table{}, prior, fmt.Errorf("refresh node inventory: %w", err)
					}
					node.VMs = guests
					next := extensions.TargetInput(prior.SourceProfile, node, nil, action)
					next.Values = prior.Values
					next.ReadGuestAgentStatuses(ctx, client, action)
					// The lightweight API omits addresses from guest-agent enrichment.
					ips := make(map[extensions.GuestRef]string, len(prior.Guests))
					for _, guest := range prior.Guests {
						ips[extensions.GuestRef{ID: guest.ID, Type: guest.Type}] = guest.IP
					}
					for i := range next.Guests {
						guest := &next.Guests[i]
						if guest.IP == "" {
							guest.IP = ips[extensions.GuestRef{ID: guest.ID, Type: guest.Type}]
						}
					}
					result, err := extensions.RunTable(ctx, p.dir, action, next, nil, extensions.CommandHost{}, nil)
					if result.Title == "" {
						result.Title = action.Label
					}
					return result, next, err
				}
			}
			var back func()
			if result.RepeatOnClose && action.PromptsForValues() {
				next := input
				if result.RepeatInput != nil {
					next.Values = result.RepeatInput
				}
				back = func() { p.execute(ctx, app, action, next, client, address, selected) }
			}
			if result.OutputView {
				app.showExternalOutput(result, back)
				return
			}
			app.showExternalTable(ctx, result, input, refresh, back)
		})
	}()
}

func (a *App) closeExternalPage(page string, focus tview.Primitive) {
	a.Pages().RemovePage(page)
	if focus != nil {
		a.SetFocus(focus)
	}
}

func (a *App) runExternalTerminal(ctx context.Context, run func() error) error {
	var terminalErr error
	a.QueueUpdateDraw(func() {
		if terminalErr = ctx.Err(); terminalErr != nil {
			return
		}
		if !a.Suspend(func() { terminalErr = run() }) {
			terminalErr = fmt.Errorf("could not hand control to the terminal")
		}
	})
	a.Sync()
	return terminalErr
}
