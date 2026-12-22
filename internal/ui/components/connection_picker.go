package components

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/keys"
	"github.com/devnullvoid/pvetui/internal/ui/theme"
)

const (
	connectionPickerHelp        = "↑↓/jk move · Space fold · f search · Enter connect · Esc quit"
	connectionPickerSearchHelp  = "Type to filter · ↑↓ move · Enter connect · Esc to list"
	connectionPickerResultsHelp = "↑↓/jk move · f edit search · Enter connect · Esc clear"
)

// PickConnection shows a centered tree of groups and profiles before the main
// application starts. The notice is shown above the tree when it is not empty.
//
// It returns the selected group or profile name, or an empty name if the user cancels.
func PickConnection(cfg *config.Config, notice string) (string, error) {
	// Apply theme configuration first, then apply to tview (same as main application)
	theme.ApplyCustomTheme(&cfg.Theme)
	theme.ApplyToTview()

	return runConnectionPicker(tview.NewApplication(), cfg, notice)
}

func runConnectionPicker(app *tview.Application, cfg *config.Config, notice string) (string, error) {
	var chosen string

	tree := tview.NewTreeView().SetTopLevel(1)
	root := buildConnectionTree(cfg)
	rows := connectionRows(root)
	show := func(shown *tview.TreeNode) {
		tree.SetRoot(shown)
		if first := shown.GetChildren(); len(first) > 0 {
			tree.SetCurrentNode(first[0])
		}
	}
	show(root)
	tree.SetSelectedFunc(func(node *tview.TreeNode) {
		if name, ok := node.GetReference().(string); ok {
			chosen = name
			app.Stop()
		}
	})

	layout := tview.NewFlex().SetDirection(tview.FlexRow)
	help := tview.NewTextView().SetText(connectionPickerHelp).SetTextColor(theme.Colors.Secondary)
	search := tview.NewInputField().SetLabel("Search: ").SetFieldBackgroundColor(theme.Colors.Background)
	search.SetChangedFunc(func(query string) {
		if query == "" {
			show(root)
			return
		}
		show(searchConnections(rows, query))
	})
	closeSearch := func() {
		search.SetText("")
		layout.ResizeItem(search, 0, 0)
		help.SetText(connectionPickerHelp)
		app.SetFocus(tree)
	}
	tree.SetDoneFunc(func(key tcell.Key) {
		switch {
		case key != tcell.KeyEscape:
		case search.GetText() != "":
			closeSearch()
		default:
			app.Stop()
		}
	})
	search.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEnter, tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
			tree.InputHandler()(event, func(tview.Primitive) {})
			return nil
		case tcell.KeyEscape:
			if search.GetText() == "" {
				closeSearch()
				return nil
			}
			// Keep the results, so that the user can move in them and choose.
			help.SetText(connectionPickerResultsHelp)
			app.SetFocus(tree)
			return nil
		}
		return event
	})
	tree.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() != tcell.KeyRune {
			return event
		}
		switch event.Rune() {
		case 'f':
			layout.ResizeItem(search, 1, 0)
			help.SetText(connectionPickerSearchHelp)
			app.SetFocus(search)
			return nil
		case ' ':
			// TreeView treats Space as Enter; here it folds the group instead.
			if node := tree.GetCurrentNode(); node != nil && len(node.GetChildren()) > 0 {
				node.SetExpanded(!node.IsExpanded())
				node.SetText(foldMarker(node.IsExpanded()) + trimFoldMarker(node.GetText()))
			}
			return nil
		}
		return event
	})

	// Fit the box to the unfolded tree and the search rows, so that it keeps its size.
	// The hidden root is counted too: its row is the search line, or a blank line.
	const frameWidth, frameAndHelpHeight = 4, 3
	width := max(tview.TaggedStringWidth(connectionPickerHelp), tview.TaggedStringWidth(notice))
	for _, row := range rows {
		width = max(width, tview.TaggedStringWidth(row.prefix+row.text))
	}
	height := frameAndHelpHeight
	root.Walk(func(*tview.TreeNode, *tview.TreeNode) bool {
		height++
		return true
	})

	layout.SetBorder(true).SetTitle(" Select connection ").SetBorderPadding(0, 0, 1, 1)
	if notice != "" {
		layout.AddItem(tview.NewTextView().SetText(notice).SetTextColor(theme.Colors.Warning), 2, 0, false)
		height += 2
	}
	layout.AddItem(tree, 0, 1, true)
	layout.AddItem(search, 0, 0, false)
	layout.AddItem(help, 1, 0, false)

	app.SetInputCapture(keys.NormalizeNavigationEvent)
	app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		// The centering helper does not paint the area around the box.
		screen.Fill(' ', tcell.StyleDefault.Background(theme.Colors.Background))
		return false
	})
	if err := app.SetRoot(newCenteredCappedModal(layout, width+frameWidth, height), true).Run(); err != nil {
		return "", fmt.Errorf("run connection picker: %w", err)
	}

	return chosen, nil
}

// buildConnectionTree puts each profile under every group it belongs to, and
// profiles without a group at the end.
func buildConnectionTree(cfg *config.Config) *tview.TreeNode {
	root := tview.NewTreeNode("")
	groups := cfg.GetGroups()
	groupNames := slices.Sorted(maps.Keys(groups))
	profileNames := slices.Sorted(maps.Keys(cfg.Profiles))

	var nameWidth, addrWidth int
	for _, name := range groupNames {
		nameWidth = max(nameWidth, tview.TaggedStringWidth(tview.Escape(name)))
	}
	for _, name := range profileNames {
		nameWidth = max(nameWidth, tview.TaggedStringWidth(tview.Escape(name)))
		addrWidth = max(addrWidth, tview.TaggedStringWidth(tview.Escape(cfg.Profiles[name].Addr)))
	}

	profileNode := func(name string) *tview.TreeNode {
		p := cfg.Profiles[name]
		text := padCell(name, nameWidth) + "  " + padCell(p.Addr, addrWidth) + "  " + tview.Escape(p.User)
		return tview.NewTreeNode(text).SetReference(name).SetColor(theme.Colors.Primary)
	}

	for _, name := range groupNames {
		members := groups[name]
		details := fmt.Sprintf("%d profiles", len(members))
		if len(members) == 1 {
			details = "1 profile"
		}
		if cfg.IsClusterGroup(name) {
			details += " · cluster"
		}

		// Member names start one column further right than group names.
		node := tview.NewTreeNode(foldMarker(true) + padCell(name, nameWidth+1) + "  " + details).
			SetReference(name).
			SetColor(theme.Colors.HeaderText)
		for _, member := range members {
			node.AddChild(profileNode(member))
		}
		root.AddChild(node)
	}

	parent := root
	if len(groupNames) > 0 {
		parent = tview.NewTreeNode("Ungrouped").SetSelectable(false).SetColor(theme.Colors.Secondary)
	}
	for _, name := range profileNames {
		if !slices.ContainsFunc(cfg.Profiles[name].Groups, func(g string) bool { return g != "" }) {
			parent.AddChild(profileNode(name))
		}
	}
	if parent != root && len(parent.GetChildren()) > 0 {
		root.AddChild(parent)
	}

	return root
}

// connectionRow is one selectable row of the tree, as the search shows it.
type connectionRow struct {
	name   string // group or profile to connect to
	prefix string // keeps the columns where they are in the tree
	text   string
	color  tcell.Color
}

// connectionRows flattens the tree. A profile in several groups has one row for
// each group, with the group name at the end.
func connectionRows(root *tview.TreeNode) []connectionRow {
	var rows []connectionRow
	var memberOf []string
	var memberWidth int

	root.Walk(func(node, parent *tview.TreeNode) bool {
		name, ok := node.GetReference().(string)
		if !ok {
			return true
		}
		row := connectionRow{name: name, prefix: "   ", text: trimFoldMarker(node.GetText()), color: node.GetColor()}
		if len(node.GetChildren()) > 0 {
			row.prefix = foldMarker(false)
		}
		group, _ := parent.GetReference().(string)
		if group != "" {
			memberWidth = max(memberWidth, tview.TaggedStringWidth(row.text))
		}
		rows = append(rows, row)
		memberOf = append(memberOf, group)
		return true
	})
	for i, group := range memberOf {
		if group != "" {
			padding := strings.Repeat(" ", memberWidth-tview.TaggedStringWidth(rows[i].text))
			rows[i].text += padding + "  (" + tview.Escape(group) + ")"
		}
	}

	return rows
}

// searchConnections returns the rows that match the query as a flat list, best
// match first.
func searchConnections(rows []connectionRow, query string) *tview.TreeNode {
	matches := matchConnections(rows, query)
	// Only without a match, try the query as two words, so that "pve2prod" finds
	// pve2 in production but "pve2" does not find pve1 by a 2 in its address.
	for i := range query {
		if len(matches) > 0 {
			break
		}
		matches = matchConnections(rows, query[:i]+" "+query[i:])
	}

	results := tview.NewTreeNode("")
	for _, m := range matches {
		results.AddChild(tview.NewTreeNode(m.prefix + m.text).SetReference(m.name).SetColor(m.color))
	}
	if len(matches) == 0 {
		results.AddChild(tview.NewTreeNode("No matches").SetSelectable(false).SetColor(theme.Colors.Secondary))
	}

	return results
}

// matchConnections returns the rows that match every word of the query, best match first.
func matchConnections(rows []connectionRow, query string) []connectionRow {
	type match struct {
		connectionRow
		span, start int
	}
	var matches []match
	for _, row := range rows {
		m, all := match{connectionRow: row}, true
		for word := range strings.FieldsSeq(query) {
			span, start, found := fuzzyMatch(word, row.text)
			m.span += span
			m.start += start
			all = all && found
		}
		if all {
			matches = append(matches, m)
		}
	}
	slices.SortStableFunc(matches, func(a, b match) int {
		return cmp.Or(cmp.Compare(a.span, b.span), cmp.Compare(a.start, b.start), strings.Compare(a.name, b.name))
	})

	matched := make([]connectionRow, 0, len(matches))
	for _, m := range matches {
		matched = append(matched, m.connectionRow)
	}

	return matched
}

// fuzzyMatch reports whether one column of text contains the characters of word in
// order, ignoring case, and gives the length and start of the shortest such part.
func fuzzyMatch(word, text string) (span, start int, found bool) {
	q, t := []rune(strings.ToLower(word)), []rune(strings.ToLower(text))
	for from := range t {
		matched := 0
		for i := from; i < len(t) && matched < len(q); i++ {
			if i > from && t[i] == ' ' && t[i-1] == ' ' {
				break // Two spaces separate the columns.
			}
			if t[i] == q[matched] {
				matched++
			} else if matched == 0 {
				break
			}
			if matched == len(q) && (!found || i-from+1 < span) {
				span, start, found = i-from+1, from, true
			}
		}
	}

	return span, start, found
}

func foldMarker(expanded bool) string {
	if expanded {
		return "▾ "
	}
	return "▸ "
}

func trimFoldMarker(text string) string {
	return strings.TrimPrefix(strings.TrimPrefix(text, foldMarker(true)), foldMarker(false))
}

// padCell escapes tview tags in text and pads it to the given display width.
func padCell(text string, width int) string {
	escaped := tview.Escape(text)
	return escaped + strings.Repeat(" ", max(0, width-tview.TaggedStringWidth(escaped)))
}
