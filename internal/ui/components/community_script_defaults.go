package components

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/devnullvoid/pvetui/internal/config"
	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
)

const communityScriptDefaultsPage = "modal:communityScriptDefaults"

func (a *App) showCommunityScriptDefaultsDialog(profileName string) {
	profile, exists := a.config.Profiles[profileName]
	if !exists || !a.communityScriptDefaultsEnabled() {
		return
	}
	previousFocus := a.GetFocus()
	closeDialog := func() {
		a.pages.RemovePage(communityScriptDefaultsPage)
		if previousFocus != nil {
			a.SetFocus(previousFocus)
		}
	}

	defaults := profile.CommunityScriptDefaults
	vlan := ""
	if defaults.VLAN != 0 {
		vlan = strconv.Itoa(defaults.VLAN)
	}
	ssh := 0
	if defaults.SSH != nil {
		ssh = 2
		if *defaults.SSH {
			ssh = 1
		}
	}

	form := newStandardForm()
	form.SetBorder(true).SetTitle(" Script Defaults: " + tview.Escape(profileName) + " ")
	ipv4Modes := []string{"", "dhcp"}
	ipv6Modes := []string{"", "auto", "dhcp", "none"}
	addMode := func(label, current string, modes, labels []string) {
		index := slices.Index(modes, current)
		if index < 0 {
			modes, labels = append(modes, current), append(labels, current)
			index = len(modes) - 1
		}
		form.AddDropDown(label, labels, index, nil)
	}
	form.AddInputField("VLAN Tag", vlan, 4, tview.InputFieldInteger, nil).
		AddInputField("Bridge", defaults.Bridge, 24, nil, nil)
	addMode("IPv4 Mode", defaults.IPv4, ipv4Modes, []string{"Upstream default", "DHCP"})
	addMode("IPv6 Mode", defaults.IPv6, ipv6Modes, []string{"Upstream default", "SLAAC", "DHCPv6", "None"})
	form.AddInputField("DNS Servers", defaults.DNSServers, 38, nil, nil).
		AddInputField("DNS Search Domain", defaults.SearchDomain, 38, nil, nil).
		AddDropDown("Guest Root SSH", []string{"Upstream default", "Enabled", "Disabled"}, ssh, nil).
		AddInputField("SSH Public Key File", defaults.SSHPublicKeyFile, 38, nil, nil).
		AddInputField("Template Storage", defaults.TemplateStorage, 24, nil, nil).
		AddInputField("Container Storage", defaults.ContainerStorage, 24, nil, nil)
	form.AddButton("Save", func() {
		read := func(label string) string {
			return strings.TrimSpace(form.GetFormItemByLabel(label).(*tview.InputField).GetText())
		}
		next := config.CommunityScriptDefaults{
			Bridge:           read("Bridge"),
			DNSServers:       read("DNS Servers"),
			SearchDomain:     read("DNS Search Domain"),
			SSHPublicKeyFile: read("SSH Public Key File"),
			TemplateStorage:  read("Template Storage"),
			ContainerStorage: read("Container Storage"),
		}
		readMode := func(label, current string, modes []string) string {
			index, _ := form.GetFormItemByLabel(label).(*tview.DropDown).GetCurrentOption()
			if index >= 0 && index < len(modes) {
				return modes[index]
			}
			return current
		}
		next.IPv4 = readMode("IPv4 Mode", defaults.IPv4, ipv4Modes)
		next.IPv6 = readMode("IPv6 Mode", defaults.IPv6, ipv6Modes)
		if text := read("VLAN Tag"); text != "" {
			tag, err := strconv.Atoi(text)
			if err != nil || tag < 1 || tag > 4094 {
				a.showMessageSafe("VLAN tag must be blank or a whole number between 1 and 4094.")
				return
			}
			next.VLAN = tag
		}
		if index, _ := form.GetFormItemByLabel("Guest Root SSH").(*tview.DropDown).GetCurrentOption(); index > 0 {
			enabled := index == 1
			next.SSH = &enabled
		}
		if _, _, err := core.ProfileInstallEnv(next, nil); err != nil {
			a.showMessageSafe(err.Error())
			return
		}
		updated := profile
		updated.CommunityScriptDefaults = next
		a.config.Profiles[profileName] = updated
		if err := a.SaveConfigPreservingSOPS(); err != nil {
			a.config.Profiles[profileName] = profile
			a.showMessageSafe(fmt.Sprintf("Failed to save script defaults: %v", err))
			return
		}
		closeDialog()
		a.header.ShowSuccess("Community Scripts defaults saved.")
	})
	form.AddButton("Cancel", closeDialog)
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			closeDialog()
			return nil
		}
		return event
	})
	a.pages.AddPage(communityScriptDefaultsPage, newCenteredCappedModal(form, 72, 25), true, true)
	a.SetFocus(form)
}

func (a *App) communityScriptDefaultsEnabled() bool {
	return core.Enabled(&a.config)
}
