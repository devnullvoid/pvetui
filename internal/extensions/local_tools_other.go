//go:build !unix && !windows

package extensions

import "os/exec"

func isolateLocalPlugin(*exec.Cmd) {}
