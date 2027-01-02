package display

import "fmt"

// FormatUptime formats uptime seconds as days, hours, and minutes.
func FormatUptime(seconds int64) string {
	if seconds <= 0 {
		return "N/A"
	}
	minutes := seconds / 60
	days := minutes / (24 * 60)
	hours := minutes / 60 % 24
	minutes %= 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}
