package components

import (
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/internal/config"
)

func TestCommunityScriptDefaultsDialog(t *testing.T) {
	for _, action := range []string{"save", "cancel", "clear", "invalid VLAN", "disabled plugin"} {
		t.Run(action, func(t *testing.T) {
			cfg := config.NewConfig()
			if action != "disabled plugin" {
				cfg.Plugins.Enabled = []string{"community-scripts"}
			}
			cfg.Profiles = map[string]config.ProfileConfig{
				"selected": {CommunityScriptDefaults: config.CommunityScriptDefaults{VLAN: 10}},
				"other":    {CommunityScriptDefaults: config.CommunityScriptDefaults{VLAN: 20}},
			}
			app := &App{
				Application: tview.NewApplication(), config: *cfg,
				configPath: filepath.Join(t.TempDir(), "config.yml"),
				pages:      tview.NewPages(), header: NewHeader(),
			}
			app.showCommunityScriptDefaultsDialog("selected")
			if action == "disabled plugin" {
				require.False(t, app.pages.HasPage(communityScriptDefaultsPage))
				require.Equal(t, 10, app.config.Profiles["selected"].CommunityScriptDefaults.VLAN)
				return
			}
			_, modal := app.pages.GetFrontPage()
			form := modal.(*centeredCappedModal).content.(*tview.Form)
			vlan := form.GetFormItemByLabel("VLAN Tag").(*tview.InputField)
			require.Equal(t, "10", vlan.GetText())
			vlan.SetText("30")
			ssh := form.GetFormItemByLabel("Guest Root SSH").(*tview.DropDown)
			ssh.SetCurrentOption(2)
			button := "Save"
			switch action {
			case "save":
				form.GetFormItemByLabel("Bridge").(*tview.InputField).SetText("vmbr0")
				form.GetFormItemByLabel("IPv4 Mode").(*tview.DropDown).SetCurrentOption(1)
				form.GetFormItemByLabel("IPv6 Mode").(*tview.DropDown).SetCurrentOption(3)
				form.GetFormItemByLabel("DNS Servers").(*tview.InputField).SetText("192.0.2.53")
				form.GetFormItemByLabel("DNS Search Domain").(*tview.InputField).SetText("example.test")
			case "cancel":
				button = "Cancel"
			case "clear":
				vlan.SetText("")
				ssh.SetCurrentOption(0)
			case "invalid VLAN":
				vlan.SetText("4095")
			}
			form.GetButton(form.GetButtonIndex(button)).InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(tview.Primitive) {})
			require.Equal(t, action == "invalid VLAN", app.pages.HasPage(communityScriptDefaultsPage))
			if action == "cancel" || action == "invalid VLAN" {
				require.Equal(t, 10, app.config.Profiles["selected"].CommunityScriptDefaults.VLAN)
				return
			}
			reloaded := config.NewConfig()
			require.NoError(t, reloaded.MergeWithFile(app.configPath))
			require.Equal(t, 20, reloaded.Profiles["other"].CommunityScriptDefaults.VLAN)
			got := reloaded.Profiles["selected"].CommunityScriptDefaults
			if action == "clear" {
				require.Empty(t, got)
				return
			}
			require.Equal(t, 30, got.VLAN)
			require.NotNil(t, got.SSH)
			require.False(t, *got.SSH)
			require.Equal(t, "vmbr0", got.Bridge)
			require.Equal(t, "dhcp", got.IPv4)
			require.Equal(t, "none", got.IPv6)
			require.Equal(t, "192.0.2.53", got.DNSServers)
			require.Equal(t, "example.test", got.SearchDomain)
		})
	}
}
