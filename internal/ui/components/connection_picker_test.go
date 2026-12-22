package components

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/internal/config"
)

// typed returns the key presses for text, followed by the given special keys.
func typed(text string, after ...tcell.Key) []tcell.Key {
	var pressed []tcell.Key
	for _, r := range text {
		pressed = append(pressed, tcell.Key(r))
	}
	return append(pressed, after...)
}

// runPicker feeds keys to the picker and returns the choice and the last drawn screen.
// The simulation screen queues at most 10 keys before the picker runs.
func runPicker(t *testing.T, cfg *config.Config, notice string, pressed ...tcell.Key) (string, string) {
	t.Helper()

	screen := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, screen.Init())
	screen.SetSize(90, 20)

	var drawn string
	app := tview.NewApplication().SetScreen(screen)
	app.SetAfterDrawFunc(func(tcell.Screen) {
		screen.Show()
		cells, width, _ := screen.GetContents()
		var out strings.Builder
		for i, cell := range cells {
			if i > 0 && i%width == 0 {
				out.WriteByte('\n')
			}
			out.WriteString(string(cell.Runes))
		}
		drawn = out.String()
	})
	for _, key := range pressed {
		// KeyCtrlC has the same value as 'C'; no test types a capital C.
		if key >= ' ' && key < tcell.KeyDEL && key != tcell.KeyCtrlC {
			screen.InjectKey(tcell.KeyRune, rune(key), tcell.ModNone)
			continue
		}
		screen.InjectKey(key, 0, tcell.ModNone)
	}

	name, err := runConnectionPicker(app, cfg, notice)
	require.NoError(t, err)

	return name, drawn
}

func TestConnectionPicker(t *testing.T) {
	const (
		space = tcell.Key(' ')
		down  = tcell.KeyDown
	)

	grouped := &config.Config{
		Profiles: map[string]config.ProfileConfig{
			"pve1":  {Addr: "https://192.0.2.1:8006", User: "root", Groups: []string{"production"}},
			"pve2":  {Addr: "https://192.0.2.2:8006", User: "root", Groups: []string{"production", "homelab"}},
			"[lab]": {Addr: "https://192.0.2.9:8006", User: "admin"},
		},
		GroupSettings: map[string]config.GroupSettingsConfig{"production": {Mode: config.GroupModeCluster}},
	}
	ungrouped := &config.Config{Profiles: map[string]config.ProfileConfig{
		"dev":  {Addr: "https://192.0.2.3:8006", User: "root"},
		"prod": {Addr: "https://192.0.2.4:8006", User: "root"},
	}}

	// Rows for grouped: homelab, pve2, production, pve1, pve2, Ungrouped (not selectable), [lab].
	tests := []struct {
		name    string
		cfg     *config.Config
		notice  string
		pressed []tcell.Key
		want    string
		shows   []string
		hides   []string
	}{
		{
			name: "enter on first group", cfg: grouped, pressed: []tcell.Key{tcell.KeyEnter}, want: "homelab",
			shows: []string{"1 profile ", "2 profiles · cluster", "Ungrouped", "[lab]", "https://192.0.2.9:8006", "admin"},
		},
		{name: "enter on group member", cfg: grouped, pressed: []tcell.Key{down, tcell.KeyEnter}, want: "pve2"},
		{name: "folded group skips its members", cfg: grouped, pressed: []tcell.Key{space, down, tcell.KeyEnter}, want: "production"},
		{name: "second space unfolds", cfg: grouped, pressed: []tcell.Key{space, space, down, tcell.KeyEnter}, want: "pve2"},
		{name: "space on a profile does not connect", cfg: grouped, pressed: []tcell.Key{down, space, tcell.KeyEscape}, want: ""},
		{name: "last row is the ungrouped profile", cfg: grouped, pressed: []tcell.Key{down, down, down, down, down, tcell.KeyEnter}, want: "[lab]"},
		{name: "ungrouped header is skipped", cfg: grouped, pressed: []tcell.Key{down, down, down, down, down, tcell.KeyUp, tcell.KeyEnter}, want: "pve2"},
		{name: "escape cancels", cfg: grouped, pressed: []tcell.Key{tcell.KeyEscape}, want: ""},
		{name: "ctrl+c cancels", cfg: grouped, pressed: []tcell.Key{tcell.KeyCtrlC}, want: ""},
		{
			name: "no groups gives a plain list", cfg: ungrouped, pressed: []tcell.Key{down, tcell.KeyEnter}, want: "prod",
			hides: []string{"Ungrouped"},
		},
		{
			name: "notice is visible", cfg: ungrouped, notice: "Profile/group 'old' not found", pressed: []tcell.Key{tcell.KeyEnter}, want: "dev",
			shows: []string{"Profile/group 'old' not found"},
		},
		{
			name: "search finds a group", cfg: grouped, pressed: typed("fprod", tcell.KeyEnter), want: "production",
			shows: []string{"Search: prod"}, hides: []string{"homelab", "Ungrouped"},
		},
		{name: "search skips letters and ignores case", cfg: grouped, pressed: typed("fPDN", tcell.KeyEnter), want: "production"},
		{name: "search matches the address", cfg: grouped, pressed: typed("f2.9", tcell.KeyEnter), want: "[lab]"},
		{name: "search puts the closest match first", cfg: grouped, pressed: typed("flab", tcell.KeyEnter), want: "[lab]"},
		{name: "search arrows move to the next match", cfg: grouped, pressed: typed("flab", down, tcell.KeyEnter), want: "homelab"},
		{
			name: "search shows a profile under each of its groups", cfg: grouped, pressed: typed("fpve2", down, tcell.KeyEnter), want: "pve2",
			shows: []string{"root  (homelab)", "root  (production)"}, hides: []string{"pve1"},
		},
		{
			name: "search words match in separate columns", cfg: grouped, pressed: typed("fe2 prod", tcell.KeyEnter), want: "pve2",
			shows: []string{"root  (production)"}, hides: []string{"(homelab)", "pve1"},
		},
		{
			name: "search by group name lists its members", cfg: grouped, pressed: typed("fhome", down, tcell.KeyEnter), want: "pve2",
			shows: []string{"▸ homelab", "root  (homelab)"}, hides: []string{"pve1", "production"},
		},
		{name: "search finds members of a folded group", cfg: grouped, pressed: typed(" fpve2", tcell.KeyEnter), want: "pve2"},
		{
			name: "enter without a match does nothing", cfg: grouped, pressed: typed("fzzz", tcell.KeyEnter, tcell.KeyCtrlC), want: "",
			shows: []string{"No matches"},
		},
		{
			name: "search words match without a space", cfg: grouped, pressed: typed("fe2prd", tcell.KeyEnter), want: "pve2",
			shows: []string{"root  (production)"}, hides: []string{"(homelab)", "pve1"},
		},
		{
			name: "escape keeps the results to choose from", cfg: grouped, pressed: typed("flab", tcell.KeyEscape, 'j', tcell.KeyEnter), want: "homelab",
			shows: []string{"Search: lab"}, hides: []string{"Ungrouped"},
		},
		{
			name: "f edits the search again", cfg: grouped, pressed: typed("fpve", tcell.KeyEscape, 'f', '2', tcell.KeyEnter), want: "pve2",
			shows: []string{"Search: pve2"}, hides: []string{"pve1"},
		},
		{
			name: "second escape clears the search, third quits", cfg: grouped,
			pressed: typed("fpve1", tcell.KeyEscape, tcell.KeyEscape, tcell.KeyEscape), want: "",
			shows: []string{"homelab", "Ungrouped"}, hides: []string{"Search:"},
		},
		{
			name: "escape closes an empty search", cfg: grouped, pressed: typed("f", tcell.KeyEscape, tcell.KeyEscape), want: "",
			shows: []string{"homelab", "Ungrouped"}, hides: []string{"Search:"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, drawn := runPicker(t, tc.cfg, tc.notice, tc.pressed...)
			require.Equal(t, tc.want, got)
			for _, text := range tc.shows {
				require.Contains(t, drawn, text)
			}
			for _, text := range tc.hides {
				require.NotContains(t, drawn, text)
			}
		})
	}

	t.Run("box is centered", func(t *testing.T) {
		_, drawn := runPicker(t, grouped, "", tcell.KeyEscape)
		lines := strings.Split(drawn, "\n")
		top := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "Select connection") })
		bottom := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "╚") })
		require.Positive(t, top)
		require.InDelta(t, top, len(lines)-1-bottom, 1)

		row := []rune(lines[top])
		left, right := slices.Index(row, '╔'), slices.Index(row, '╗')
		require.Positive(t, left)
		require.InDelta(t, left, len(row)-1-right, 1)
	})
}
