package components

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ui/theme"
	"github.com/devnullvoid/pvetui/internal/version"
)

const pluginPackagesPage = "modal:plugin-packages"

type pluginPackageMenu struct {
	app         *App
	previous    tview.Primitive
	root        string
	registry    *extensions.RegistryClient
	registryURL string
	query       string
}

func (a *App) showManagePluginsDialog() {
	menu := &pluginPackageMenu{
		app: a, previous: a.GetFocus(), root: extensions.Directory(),
		registry: extensions.NewRegistryClient(nil), registryURL: extensions.ResolveRegistryURL(a.Config().Plugins.Registry),
	}
	menu.home()
}

func (m *pluginPackageMenu) home() {
	back := func() { m.app.closeExternalPage(pluginPackagesPage, m.previous) }
	list := m.newList("Manage Plugins", back)
	list.AddItem("Installed Plugins", "", 'i', m.installed)
	list.AddItem("Browse Registry", "", 'b', m.search)
	list.AddItem("Enable or Disable Plugins", "", 'e', func() {
		manifests, ok := m.readInstalled()
		if !ok {
			return
		}
		if len(manifests) == 0 {
			m.notice("No plugins are installed. Browse the registry to install a plugin.", m.home)
			return
		}
		m.showEnablement(manifests)
	})
	list.AddItem("Close", "", 0, back)
	m.present(list, 48, 8)
}

func (m *pluginPackageMenu) readInstalled() ([]extensions.Manifest, bool) {
	manifests, _, err := extensions.Discover(m.root)
	if err != nil {
		m.notice(pluginMenuText(err.Error()), m.home)
		return nil, false
	}
	return manifests, true
}

func (m *pluginPackageMenu) installed() {
	manifests, ok := m.readInstalled()
	if !ok {
		return
	}
	if len(manifests) == 0 {
		m.notice("No plugins are installed.", m.home)
		return
	}
	list := m.newList("Installed Plugins", m.home).ShowSecondaryText(true)
	for _, manifest := range manifests {
		state := "Disabled"
		if extensions.Enabled(m.app.config.Plugins.Enabled, manifest.ID) {
			state = "Enabled"
		}
		list.AddItem(pluginMenuText(manifest.Name), manifest.ID+" · "+state, 0, func() {
			m.installedActions(manifest.ID, manifest.Name)
		})
	}
	m.present(list, 64, min(22, len(manifests)*2+4))
}

func (m *pluginPackageMenu) installedActions(id, name string) {
	list := m.newList(pluginMenuText(name), m.installed)
	list.AddItem("Check for Update", "", 'u', func() { m.lookupUpdate(id) })
	list.AddItem("Remove Plugin", "", 'r', func() {
		back := func() { m.installedActions(id, name) }
		m.confirm("Remove Plugin", "Remove "+pluginMenuText(name)+"? Its plugin data will be preserved.", back, func() {
			m.work("Removing plugin…", false, func(context.Context) error {
				return extensions.RemovePackage(m.root, id)
			}, func(err error) {
				if err != nil {
					m.notice(pluginMenuText(err.Error()), back)
					return
				}
				m.notice("Plugin removed. Restart pvetui to refresh the plugin menus.", m.home)
			})
		})
	})
	list.AddItem("Back", "", 0, m.installed)
	m.present(list, 64, 7)
}

func (m *pluginPackageMenu) search() {
	form := newStandardForm()
	form.SetBorder(true).SetTitle(" Browse Registry ")
	form.AddInputField("Registry URL", m.registryURL, 62, nil, func(value string) { m.registryURL = strings.TrimSpace(value) })
	form.AddInputField("Search", m.query, 35, nil, func(value string) { m.query = value })
	form.AddButton("Search", func() {
		m.loadRegistry(m.search, func(index extensions.RegistryIndex) {
			host := version.GetBuildInfo()
			results, err := index.Search(m.query, host.Version, host.OS+"-"+host.Arch)
			if err != nil {
				m.notice(pluginMenuText(err.Error()), m.search)
				return
			}
			m.searchResults(results)
		})
	})
	form.AddButton("Back", m.home)
	form.SetCancelFunc(m.home)
	m.present(form, 86, 12)
}

func (m *pluginPackageMenu) searchResults(results []extensions.RegistrySelection) {
	if len(results) == 0 {
		m.notice("No compatible plugins matched your search.", m.search)
		return
	}
	installed, ok := m.readInstalled()
	if !ok {
		return
	}
	installedIDs := make(map[string]bool, len(installed))
	for _, manifest := range installed {
		installedIDs[manifest.ID] = true
	}
	list := m.newList("Registry Results", m.search).ShowSecondaryText(true)
	for _, result := range results {
		update := installedIDs[result.ID]
		label := result.ID + " · " + result.Version + " · " + pluginMenuText(result.Publisher)
		if update {
			label += " · Installed"
		}
		list.AddItem(pluginMenuText(result.Name), label, 0, func() {
			m.offerRelease(result, update, func() { m.searchResults(results) })
		})
	}
	m.present(list, 86, min(24, len(results)*2+4))
}

func (m *pluginPackageMenu) lookupUpdate(id string) {
	back := m.installed
	m.loadRegistry(back, func(index extensions.RegistryIndex) {
		host := version.GetBuildInfo()
		result, err := index.Resolve(id, "", host.Version, host.OS+"-"+host.Arch)
		if err != nil {
			m.notice(pluginMenuText(err.Error()), back)
			return
		}
		m.offerRelease(result, true, back)
	})
}

func (m *pluginPackageMenu) loadRegistry(back func(), done func(extensions.RegistryIndex)) {
	indexURL := m.registryURL
	if indexURL == "" {
		m.notice("Enter an HTTPS registry URL in Browse Registry.", back)
		return
	}
	var index extensions.RegistryIndex
	m.work("Loading registry…", true, func(ctx context.Context) error {
		var err error
		index, err = m.registry.Load(ctx, indexURL)
		return err
	}, func(err error) {
		if err != nil {
			m.notice(pluginMenuText(err.Error()), back)
			return
		}
		done(index)
	})
}

func (m *pluginPackageMenu) offerRelease(result extensions.RegistrySelection, update bool, back func()) {
	action, progress := "Install Plugin", "Installing plugin…"
	change := m.registry.Install
	if update {
		action, progress = "Update Plugin", "Updating plugin…"
		change = m.registry.Update
	}
	bounds := "pvetui ≥ " + result.MinPvetui
	if result.Before != "" {
		bounds += " and < " + result.Before
	}
	details := pluginMenuText(result.Name) + " " + result.Version + "\n" +
		"Publisher: " + pluginMenuText(result.Publisher) + "\n" +
		"Source: " + pluginMenuText(result.Repository) + "\n" +
		"Platform: " + result.Platform + " · " + bounds
	if result.Description != "" {
		details += "\n\n" + pluginMenuText(result.Description)
	}
	m.confirm(action, details, back, func() {
		m.work(progress, true, func(ctx context.Context) error {
			_, err := change(ctx, m.root, result)
			return err
		}, func(err error) {
			if err != nil {
				m.notice(pluginMenuText(err.Error()), back)
				return
			}
			message := "Plugin installed. Enable it in Manage Plugins and restart pvetui."
			if update {
				message = "Plugin updated. Restart pvetui to load the new release."
			}
			m.notice(message, m.home)
		})
	})
}

func (m *pluginPackageMenu) work(title string, cancellable bool, run func(context.Context) error, done func(error)) {
	ctx, cancel := context.WithCancel(m.app.ctx)
	modal := tview.NewModal().SetText(title).SetTextColor(theme.Colors.Primary)
	if cancellable {
		modal.AddButtons([]string{"Cancel"}).SetDoneFunc(func(int, string) {
			cancel()
			modal.SetText("Cancelling…")
		})
	}
	m.present(modal, 72, 10)
	go func() {
		defer cancel()
		err := run(ctx)
		if m.app.ctx.Err() == nil {
			m.app.QueueUpdateDraw(func() { done(err) })
		}
	}()
}

func (m *pluginPackageMenu) newList(title string, back func()) *tview.List {
	list := tview.NewList().ShowSecondaryText(false).SetHighlightFullLine(true).
		SetSelectedStyle(tcell.StyleDefault.Background(theme.Colors.Selection).Foreground(theme.Colors.Primary).Attributes(tcell.AttrReverse)).
		SetSecondaryTextColor(theme.Colors.Secondary)
	list.SetBorder(true).SetTitle(" " + title + " ")
	navigate := createNavigationInputCapture(m.app, nil, nil)
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2:
			back()
			return nil
		}
		return navigate(event)
	})
	return list
}

func (m *pluginPackageMenu) confirm(title, message string, back, yes func()) {
	m.present(CreateConfirmDialog(title, message, yes, back).SetFocus(1), 88, 18)
}

func (m *pluginPackageMenu) notice(message string, back func()) {
	modal := tview.NewModal().SetText(message).SetTextColor(theme.Colors.Primary).
		AddButtons([]string{"OK"}).SetDoneFunc(func(int, string) { back() })
	m.present(modal, 78, 14)
}

func (m *pluginPackageMenu) present(view tview.Primitive, width, height int) {
	m.app.pages.AddPage(pluginPackagesPage, newCenteredCappedModal(view, width, height), true, true)
	m.app.SetFocus(view)
}

func pluginMenuText(value string) string {
	return tview.Escape(extensions.PlainText(value))
}
