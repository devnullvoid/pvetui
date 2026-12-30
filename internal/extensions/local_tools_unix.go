//go:build unix

package extensions

import (
	"os/exec"
	"syscall"
)

func isolateLocalPlugin(cmd *exec.Cmd) {
	// Ctrl+C belongs to the foreground tool, not to the protocol process.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
