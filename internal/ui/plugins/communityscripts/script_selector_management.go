package communityscripts

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/internal/ui/theme"
	"github.com/devnullvoid/pvetui/internal/ui/utils"
	"github.com/devnullvoid/pvetui/pkg/api"
)

// formatScriptInfo formats the script information for display.
func (s *ScriptSelector) formatScriptInfo(script Script) string {
	var sb strings.Builder

	labelColor := theme.ColorToTag(theme.Colors.Warning)
	fmt.Fprintf(&sb, "[%s]Name:[-] %s\n\n", labelColor, script.Name)
	description := script.Description
	if strings.TrimSpace(description) == "" {
		description = "No description available."
	}
	fmt.Fprintf(&sb, "[%s]Description:[-] %s\n\n", labelColor, tview.Escape(description))

	if script.Type == scriptTypeCT {
		fmt.Fprintf(&sb, "[%s]Type:[-] Container Template\n", labelColor)
	} else if script.Type == scriptTypeVM {
		fmt.Fprintf(&sb, "[%s]Type:[-] Virtual Machine\n", labelColor)
	} else {
		fmt.Fprintf(&sb, "[%s]Type:[-] %s\n", labelColor, script.Type)
	}
	target := script.Target
	switch target {
	case "node-create":
		target = "Proxmox node (creates a guest)"
	case "node":
		target = "Proxmox node"
	case "node-or-guest":
		target = "Proxmox node or existing LXC"
	case "unknown":
		target = "Unknown"
	}
	if target != "" {
		fmt.Fprintf(&sb, "[%s]Target:[-] %s\n", labelColor, target)
	}

	if script.IsDev {
		fmt.Fprintf(&sb, "[%s]Status:[-] In Development\n", labelColor)
		fmt.Fprintf(&sb, "[%s]Source Repo:[-] community-scripts/DevScripts\n", labelColor)
	} else {
		fmt.Fprintf(&sb, "[%s]Source Repo:[-] community-scripts/ProxmoxVE\n", labelColor)
	}

	if script.ScriptPath != "" {
		fmt.Fprintf(&sb, "[%s]Script Path:[-] %s\n", labelColor, script.ScriptPath)
	}

	if script.DiscoveryOnly {
		fmt.Fprintf(&sb, "[%s]Catalog:[-] GitHub fallback. The script file is checked before installation, but upstream install status is unavailable.\n", labelColor)
	}

	if script.Slug != "" {
		pageURL := fmt.Sprintf("https://community-scripts.org/scripts/%s", script.Slug)
		fmt.Fprintf(&sb, "[%s]Script Page:[-] %s\n", labelColor, pageURL)
	}

	if script.ScriptPath != "" {
		installCmd := fmt.Sprintf(`bash -c "$(curl -fsSL %s)"`, rawScriptURL(script))
		fmt.Fprintf(&sb, "[%s]Install Command:[-] %s\n", labelColor, installCmd)
	}

	if script.Website != "" {
		fmt.Fprintf(&sb, "[%s]Website:[-] %s\n", labelColor, tview.Escape(script.Website))
	}

	if script.Documentation != "" {
		fmt.Fprintf(&sb, "[%s]Documentation:[-] %s\n", labelColor, tview.Escape(script.Documentation))
	}
	if len(script.Categories) > 0 {
		fmt.Fprintf(&sb, "[%s]Categories:[-] %s\n", labelColor, tview.Escape(strings.Join(script.Categories, ", ")))
	}
	if script.InterfacePort > 0 {
		fmt.Fprintf(&sb, "[%s]Interface Port:[-] %d\n", labelColor, script.InterfacePort)
	}
	if script.ConfigPath != "" {
		fmt.Fprintf(&sb, "[%s]Config Path:[-] %s\n", labelColor, tview.Escape(script.ConfigPath))
	}

	if script.DateCreated != "" {
		fmt.Fprintf(&sb, "[%s]Date Created:[-] %s\n", labelColor, tview.Escape(script.DateCreated))
	}

	fmt.Fprintf(&sb, "\n[%s]Target Node:[-] %s\n", labelColor, s.node.Name)

	if s.vm != nil {
		fmt.Fprintf(&sb, "[%s]Context:[-] VM %s\n", labelColor, s.vm.Name)
	}

	if s.vm != nil {
		fmt.Fprintf(&sb, "\n[%s]Note:[-] This will execute the script inside the selected LXC via pct exec over SSH.", labelColor)
	} else {
		fmt.Fprintf(&sb, "\n[%s]Note:[-] This will execute the script on the selected node via SSH.", labelColor)
	}

	if script.Type == scriptTypeCT {
		sb.WriteString(" This will create a new LXC container.")
	} else if script.Type == scriptTypeVM {
		sb.WriteString(" This will create a new virtual machine.")
	}

	if script.IsDev {
		sb.WriteString(" This script is in development and is sourced from the dev repository.")
	}

	return sb.String()
}

// installScript installs the selected script.
func (s *ScriptSelector) installScript(script Script, profileEnv []core.EnvOverride) {
	if script.IsDeleted || script.IsDisabled {
		s.app.ShowMessageSafe("This script is not currently installable.")
		return
	}

	if script.DiscoveryOnly {
		resolved, err := core.ParseRepositoryScript(script.ScriptPath)
		if err != nil {
			s.app.ShowMessageSafe(err.Error())
			return
		}
		script = resolved
	}

	if err := core.VerifyScriptURL(script); err != nil {
		s.app.ShowMessageSafe(err.Error())
		return
	}

	// Temporarily suspend the UI for interactive script installation (same pattern as working shell functions)
	success := false
	s.app.Suspend(func() {
		// Install the script interactively
		fmt.Printf("Installing %s...\n", script.Name)

		var exitCode int
		var err error
		if s.vm != nil && s.vm.Type == api.VMTypeLXC {
			exitCode, err = InstallScriptInLXC(s.user, s.nodeIP, s.vm.ID, script, false)
		} else if profileEnv != nil {
			ssh := s.app.Config().ResolveSSHSettings(s.node.SourceProfile)
			exitCode, err = core.InstallScriptWithOptions(context.Background(), core.InstallOptions{
				User: s.user, Host: s.nodeIP, Keyfile: ssh.SSHKeyfile, JumpHost: ssh.SSHJumpHost,
				Script: script, Env: profileEnv, Preset: "default",
			})
			utils.WaitForEnterToReturn(err, "Script installation completed successfully!", "Script installation failed")
		} else {
			exitCode, err = InstallScript(s.user, s.nodeIP, script, false)
		}
		if err != nil {
			fmt.Printf("\nScript installation failed (exit=%d): %v\n", exitCode, err)
			// Keep selector open and skip refresh on failure.
			return
		}
		success = true
		// No waiting inside suspend block - let it complete naturally like working shell functions
	})

	if !success {
		// Do not close selector or refresh on failure.
		return
	}

	// Fix for tview suspend/resume issue - sync the application after suspend
	s.app.Sync()
	// Give the terminal a brief moment to fully restore before UI operations to avoid blank screens
	go func() {
		time.Sleep(150 * time.Millisecond)
		// Only clear cache and refresh after a successful install
		// (we reached here only when install succeeded)
		s.app.ClearAPICache()
		s.app.QueueUpdateDraw(func() {
			// Close selector to return to main UI before refreshing
			s.Hide()
		})
		// Kick off a full refresh; it manages its own UI updates
		s.app.ManualRefresh()
	}()
}

// onSearchChanged is called when the search input changes.
func (s *ScriptSelector) onSearchChanged(text string) {
	// If search is empty, show all scripts
	if text == "" {
		s.filteredScripts = s.scripts
	} else {
		// Filter scripts based on search text
		s.filteredScripts = []Script{}
		searchLower := strings.ToLower(text)

		for _, script := range s.scripts {
			// Search in name, description, and type
			if strings.Contains(strings.ToLower(script.Name), searchLower) ||
				strings.Contains(strings.ToLower(script.Description), searchLower) ||
				strings.Contains(strings.ToLower(script.Type), searchLower) {
				s.filteredScripts = append(s.filteredScripts, script)
			}
		}
	}

	// Update the script list
	s.scriptList.Clear()

	for _, script := range s.filteredScripts {
		secondaryText := script.Description

		if script.DiscoveryOnly {
			secondaryText = script.ScriptPath
		} else if script.IsDev {
			secondaryText = "DEV: " + secondaryText
		}

		// Truncate description if too long
		if len(secondaryText) > 100 {
			secondaryText = secondaryText[:99] + "..."
		}

		// Add item without selection function - we handle Enter manually
		s.scriptList.AddItem(script.Name, secondaryText, 0, nil) // Remove shortcut label
	}

	// If we're in search mode and there are results, reset selection to first item
	if s.searchActive && len(s.filteredScripts) > 0 {
		s.scriptList.SetCurrentItem(0)
	}
}

// fetchScriptsForCategory fetches scripts for the selected category.
func (s *ScriptSelector) fetchScriptsForCategory(category ScriptCategory) {
	// Prevent multiple concurrent requests
	if s.isLoading {
		return
	}

	// Show loading indicator both in header and in modal
	s.isLoading = true
	s.app.Header().ShowLoading(fmt.Sprintf("Fetching %s scripts", category.Name))

	// Switch to loading page immediately and set focus
	s.pages.SwitchToPage("loading")
	// Set focus to the pages component so the loading page can receive input
	s.app.SetFocus(s.pages)
	// Start the loading animation
	s.startLoadingAnimation()

	// Fetch scripts in a goroutine to prevent UI blocking
	go func() {
		fetchedScripts, err := GetScriptsByCategory(category.Path)

		// Update UI on the main thread
		s.app.QueueUpdateDraw(func() {
			// Stop loading indicator and reset loading state
			s.stopLoadingAnimation()
			s.isLoading = false
			s.app.Header().StopLoading()

			if err != nil {
				// Show error message and go back to categories
				s.pages.SwitchToPage("categories")
				s.app.SetFocus(s.categoryList)
				s.app.ShowMessageSafe(fmt.Sprintf("Error fetching scripts: %v", err))

				return
			}

			fetchedScripts = s.filterScriptsForTarget(fetchedScripts)

			// Sort scripts alphabetically by name
			sort.Slice(fetchedScripts, func(i, j int) bool {
				return fetchedScripts[i].Name < fetchedScripts[j].Name
			})

			s.scripts = fetchedScripts
			s.onSearchChanged("")

			// Set up input capture on the script list (only once, not every time)
			if s.scriptList.GetInputCapture() == nil {
				s.scriptList.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
					if event.Key() == tcell.KeyBackspace || event.Key() == tcell.KeyBackspace2 {
						// Go back to category list (handle both backspace variants)
						s.pages.SwitchToPage("categories")
						s.app.SetFocus(s.categoryList)

						return nil
					} else if event.Key() == tcell.KeyEscape {
						if len(s.searchInput.GetText()) > 0 {
							// Clear search and show all scripts
							s.searchInput.SetText("")
							s.searchActive = false
							s.app.SetFocus(s.scriptList)
						} else {
							s.pages.SwitchToPage("categories")
							s.app.SetFocus(s.categoryList)
						}

						return nil
					} else if event.Key() == tcell.KeyEnter {
						// Manually trigger the script selection using filtered scripts
						idx := s.scriptList.GetCurrentItem()
						if idx >= 0 && idx < len(s.filteredScripts) {
							script := s.filteredScripts[idx]

							selectFunc := s.createScriptSelectFunc(script)
							if selectFunc != nil {
								selectFunc()
							}
						}

						return nil
					} else if event.Key() == tcell.KeyRune {
						// Handle VI-like navigation and search activation
						switch event.Rune() {
						case 'j': // VI-like down navigation
							return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
						case 'k': // VI-like up navigation
							return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
						case 'h': // VI-like left navigation - go back to categories
							s.pages.SwitchToPage("categories")
							s.app.SetFocus(s.categoryList)

							return nil
						case 'l': // VI-like right navigation - no action (already at rightmost)
							return nil
						case '/': // Activate search
							s.searchActive = true
							s.app.SetFocus(s.searchInput)

							return nil
						}
					}
					// Let all other keys (including arrows and Tab) pass through normally
					return event
				})
			}

			// Set up input capture on search input field
			if s.searchInput.GetInputCapture() == nil {
				s.searchInput.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
					if event.Key() == tcell.KeyEscape {
						// Clear search and return to script list
						s.searchInput.SetText("")
						s.searchActive = false
						s.app.SetFocus(s.scriptList)

						return nil
					} else if event.Key() == tcell.KeyEnter {
						// Move focus to script list
						s.searchActive = false
						s.app.SetFocus(s.scriptList)

						return nil
					}
					// Let all other keys (including Tab) pass through normally
					return event
				})
			}

			// Clear search input for new category
			s.searchInput.SetText("")
			s.searchActive = false

			// Switch to scripts page and set focus
			s.pages.SwitchToPage("scripts")
			s.app.SetFocus(s.scriptList)

			// Show success message in header
			s.app.Header().ShowSuccess(fmt.Sprintf("Loaded %d %s scripts", len(fetchedScripts), category.Name))
		})
	}()
}

func (s *ScriptSelector) filterScriptsForTarget(scripts []Script) []Script {
	if s.vm == nil {
		return scripts
	}

	filtered := make([]Script, 0, len(scripts))
	for _, script := range scripts {
		if script.SupportsGuestInstall() {
			filtered = append(filtered, script)
		}
	}

	return filtered
}

// createScriptSelectFunc creates a script selection handler for a specific script.
func (s *ScriptSelector) createScriptSelectFunc(script Script) func() {
	return func() {
		s.showScriptInfo(script)
	}
}
