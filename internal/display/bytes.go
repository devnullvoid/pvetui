package display

import "fmt"

// FormatBytes displays byte counts in GB, TB, or PB.
func FormatBytes(bytes int64) string {
	const (
		GB = 1024 * 1024 * 1024
		TB = 1024 * GB
		PB = 1024 * TB
	)

	bytesFloat := float64(bytes)

	switch {
	case bytes >= PB:
		return fmt.Sprintf("%.2f PB", bytesFloat/PB)
	case bytes >= TB:
		return fmt.Sprintf("%.2f TB", bytesFloat/TB)
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", bytesFloat/GB)
	default:
		// For values less than 1GB, still show in GB with decimals
		return fmt.Sprintf("%.2f GB", bytesFloat/GB)
	}
}
