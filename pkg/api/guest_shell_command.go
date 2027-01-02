package api

import "strings"

// GuestShellCommand wraps a shell command in the appropriate interpreter for
// the guest OS.
func GuestShellCommand(osType, command string) []string {
	if strings.HasPrefix(strings.ToLower(osType), "win") {
		return []string{
			"powershell.exe",
			"-NoProfile",
			"-NonInteractive",
			"-ExecutionPolicy", "Bypass",
			"-Command", command,
		}
	}

	return []string{"/bin/sh", "-c", command}
}
